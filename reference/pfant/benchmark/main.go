//go:build ignore

// SPDX-License-Identifier: GPL-3.0-or-later

// This Linux benchmark driver uses the public SDK and writes PFANT's files.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/atomic"
	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/molecular"
	"github.com/mssr87/gofant/pfantio"
	"github.com/mssr87/gofant/spectrum"
	"github.com/mssr87/gofant/synthesis"
)

func must[T any](value T, err error) T {
	check(err)
	return value
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	log.SetFlags(0)
	if os.Args[1] == "measure" {
		measure(os.Args[2], os.Args[3:])
		return
	}
	phase := os.Args[1]
	workers := must(strconv.Atoi(os.Args[2]))
	if phase == "atmosphere-batch" || phase == "pipeline-batch" {
		paths := must(filepath.Glob("targets/*/main.dat"))
		writeAtmosphereBatch(paths, workers)
		if phase == "pipeline-batch" {
			writePipelineBatch(paths, workers, must(strconv.ParseFloat(os.Args[3], 64)))
		}
		return
	}
	if phase == "nulbad" {
		writeBroadenedSpectra(workers, must(strconv.ParseFloat(os.Args[4], 64)), must(strconv.ParseFloat(os.Args[5], 64)))
		return
	}
	config := readConfig("main.dat")
	if phase == "innewmarcs" || (phase == "pipeline" || phase == "pipeline-nulbad") {
		writeAtmosphere(config)
	}
	if phase == "hydro2" || (phase == "pipeline" || phase == "pipeline-nulbad") {
		writeHydrogen(config, workers)
	}
	if phase == "pfant" || (phase == "pipeline" || phase == "pipeline-nulbad") {
		writeSpectra(config, workers, must(strconv.ParseFloat(os.Args[3], 64)), readCatalogs(workers))
	}
	if phase == "pipeline-nulbad" {
		writeBroadenedSpectra(workers, must(strconv.ParseFloat(os.Args[4], 64)), must(strconv.ParseFloat(os.Args[5], 64)))
	}
}

func measure(label string, command []string) {
	logFile := must(os.CreateTemp("", "gofant-benchmark-*.log"))
	defer os.Remove(logFile.Name())
	defer logFile.Close()
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	start := time.Now()
	err := cmd.Run()
	elapsed := time.Since(start)
	if err != nil {
		details := must(os.ReadFile(logFile.Name()))
		log.Print(string(details))
		check(err)
	}
	usage := cmd.ProcessState.SysUsage().(*syscall.Rusage)
	fmt.Printf("%s,%.6f,%d\n", label, elapsed.Seconds(), usage.Maxrss)
}

func writeAtmosphere(config pfantio.HydrogenConfig) {
	source := must(os.Open("grid.moo"))
	defer source.Close()
	grid := must(pfantio.ReadMOOGrid(source, must(source.Stat()).Size()))
	model, opacity, _, err := grid.Grid().InterpolateWithOpacity(config.Parameters, atmosphere.Options{}, grid.ReadOpacity)
	check(err)
	check(writeAtmosphereFiles(".", model, opacity))
}

func writeAtmosphereBatch(paths []string, workers int) {
	if len(paths) == 0 {
		log.Fatal("no atmosphere targets")
	}
	targets := make([]atmosphere.Parameters, 0, len(paths))
	for _, path := range paths {
		targets = append(targets, readConfig(path).Parameters)
	}
	source := must(os.Open("grid.moo"))
	defer source.Close()
	grid := must(pfantio.ReadMOOGrid(source, must(source.Stat()).Size()))
	check(grid.Grid().InterpolateOpacityBatch(context.Background(), targets,
		atmosphere.OpacityBatchOptions{Workers: workers}, grid.ReadOpacity,
		func(i int, result atmosphere.OpacityResult) error {
			return writeAtmosphereFiles(filepath.Dir(paths[i]), result.Model, result.Opacity)
		}))
}

func writeAtmosphereFiles(dir string, model atmosphere.Model, opacity atmosphere.Opacity) error {
	if err := writeFile(filepath.Join(dir, "modeles.mod"), func(file *os.File) error {
		return pfantio.WriteModel(file, model)
	}); err != nil {
		return err
	}
	return writeFile(filepath.Join(dir, "modeles.opa"), func(file *os.File) error {
		return pfantio.WriteOpacity(file, model, opacity)
	})
}

func writeFile(name string, write func(*os.File) error) error {
	file, err := os.Create(name)
	if err != nil {
		return err
	}
	err = write(file)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func readAtmosphere(config pfantio.HydrogenConfig) atmosphere.Model {
	source := must(os.Open("modeles.mod"))
	defer source.Close()
	models := must(pfantio.ReadModelGrid(source))
	model := models[0]
	model.Parameters = config.Parameters
	return model
}

func writeHydrogen(config pfantio.HydrogenConfig, workers int) {
	model := readAtmosphere(config)
	table := must(pfantio.ReadIonizationTable(must(os.Open("absoru2.dat"))))
	rows := config.HydrogenLines(must(pfantio.ReadHydrogenMap(must(os.Open("hmap.dat")))))
	transitions := make([]hydrogen.Transition, len(rows))
	for i, row := range rows {
		transitions[i] = hydrogen.Transition{
			LowerLevel: row.LowerLevel, UpperLevel: row.UpperLevel,
			CenterAngstrom: row.CenterAngstrom, ExcitationEV: row.ExcitationEV, C1: row.C1,
		}
	}
	profiles, _, err := hydrogen.CalculateProfilesWithFlux(model, table, transitions,
		hydrogen.ProfileOptions{MicroturbulenceKMS: config.MicroturbulenceKMS, Workers: workers},
		hydrogen.FluxOptions{UseDiskPosition: config.UseDiskPosition, Mu: config.Mu})
	check(err)
	for i, profile := range profiles {
		file := must(os.Create(rows[i].Filename))
		check(pfantio.WriteHydrogenProfile(file, model, profile.WavelengthsAngstrom, profile.Depth))
		check(file.Close())
	}
}

func readConfig(path string) pfantio.HydrogenConfig {
	file := must(os.Open(path))
	defer file.Close()
	return must(pfantio.ReadHydrogenConfig(file))
}

type spectrumCatalogs struct {
	transitions []atomic.Transition
	partitions  map[string]atomic.PartitionTable
	molecules   []molecular.Species
}

func readCatalogs(workers int) spectrumCatalogs {
	atoms := must(os.Open("atoms.dat"))
	defer atoms.Close()
	partitions := must(os.Open("partit.dat"))
	defer partitions.Close()
	molecules := must(os.Open("molecules.dat"))
	defer molecules.Close()
	lines := must(pfantio.ReadLineCatalogs(atoms, molecules, workers))
	return spectrumCatalogs{
		transitions: lines.Atomic,
		partitions:  must(pfantio.ReadAtomicPartitions(partitions)),
		molecules:   lines.Molecular,
	}
}

func writePipelineBatch(paths []string, workers int, width float64) {
	root := must(os.Getwd())
	catalogs := readCatalogs(workers)
	for _, path := range paths {
		check(os.Chdir(filepath.Dir(path)))
		config := readConfig("main.dat")
		writeHydrogen(config, workers)
		writeSpectra(config, workers, width, catalogs)
		check(os.Chdir(root))
	}
}

func writeSpectra(config pfantio.HydrogenConfig, workers int, width float64, catalogs spectrumCatalogs) {
	model, opacity, err := pfantio.ReadOpacity(must(os.Open("modeles.opa")), readAtmosphere(config))
	check(err)
	ionization := must(pfantio.ReadIonizationTable(must(os.Open("absoru2.dat"))))
	dissociation := must(pfantio.ReadDissociationTable(must(os.Open("dissoc.dat"))))
	abundance := config.Parameters.FeH
	waves, depth, err := pfantio.ReadHydrogenProfile(must(os.Open("Halpha")), len(model.Layers))
	check(err)
	options := synthesis.SpectrumOptions{
		Flux:     synthesis.FluxOptions{UseDiskPosition: config.UseDiskPosition, Mu: config.Mu},
		Hydrogen: &hydrogen.OpticalDepthProfile{WavelengthsAngstrom: waves, Depth: depth, Layers: len(model.Layers)},
		Atomic: &synthesis.AtomicOptions{
			Transitions:           catalogs.transitions,
			Partitions:            catalogs.partitions,
			AbundancesPerHydrogen: must(pfantio.ReadAtomicAbundances(must(os.Open("abonds.dat")), abundance)),
			MicroturbulenceKMS:    config.MicroturbulenceKMS, Dissociation: &dissociation, AbundanceOffsetDex: abundance,
		},
		Molecular: &synthesis.MolecularOptions{
			Species:            catalogs.molecules,
			MicroturbulenceKMS: config.MicroturbulenceKMS, Dissociation: &dissociation, AbundanceOffsetDex: abundance,
		},
	}
	span := synthesis.Interval{StartAngstrom: config.LowerAngstrom, EndAngstrom: config.UpperAngstrom, StepAngstrom: .02}
	header := pfantio.SpectrumFileHeader{
		Title: model.Title, TemperatureK: config.Parameters.TemperatureK, LogGravityCGS: config.Parameters.LogGravityCGS,
		AbundanceOffsetDex: abundance, HeliumAbundance: model.HeliumAbundance,
		StartAngstrom: span.StartAngstrom, EndAngstrom: span.EndAngstrom, StepAngstrom: span.StepAngstrom,
		PlotScaleX: 5, PlotScaleY: 1, FWHMAngstrom: .12,
	}
	spec, cont, norm := must(os.Create("flux.spec")), must(os.Create("flux.cont")), must(os.Create("flux.norm"))
	writers := pfantio.SpectrumFileWriters{Line: spec, Continuum: cont, Normalized: norm}
	var writer *pfantio.SpectrumFileWriter
	check(synthesis.StreamSpectrumBlocks(context.Background(), model, opacity, ionization, span, width, options,
		synthesis.BlockOptions{Workers: workers}, func(index, count int, block synthesis.Spectrum) error {
			if index == 0 {
				var err error
				writer, err = pfantio.NewSpectrumFileWriter(writers, header, count)
				if err != nil {
					return err
				}
			}
			return writer.WriteBlock(pfantio.SpectrumBlock(block))
		}))
	check(writer.Finish())
	check(spec.Close())
	check(cont.Close())
	check(norm.Close())
}

func writeBroadenedSpectra(workers int, step, fwhm float64) {
	for _, name := range []string{"flux.spec", "flux.cont", "flux.norm"} {
		source := must(os.Open(name))
		file := must(pfantio.ReadLegacySpectrum(source))
		check(source.Close())
		result := must(spectrum.Process(file.Spectrum, spectrum.Options{Workers: workers, StepAngstrom: step, FWHMAngstrom: fwhm}))
		check(writeFile(name+".cv", func(output *os.File) error {
			return pfantio.WriteNulbadSpectrum(output, file, result)
		}))
	}
}
