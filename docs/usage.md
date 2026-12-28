# Using GoFANT

Run the full pipeline in memory or use the SDK stages individually.

- [Run the full pipeline](#run-the-full-pipeline)
- [Run a hosted example](#run-a-hosted-example)
- [Run a batch of targets](#run-a-batch-of-targets)
- [Interpolate a MARCS atmosphere](#load-a-pfant-grid)
- [Calculate hydrogen line profiles](#calculate-a-hydrogen-line-profile)
- [Synthesize spectra](#calculate-a-continuum-spectrum) and [write PFANT files](#write-pfant-spectrum-files)
- [Broaden and resample a spectrum](#broaden-and-resample-a-pfant-spectrum)

## Run the full pipeline

Use `gofant.Inputs.Run(ctx, options)` to interpolate an atmosphere and
opacity, calculate hydrogen profiles, synthesize a spectrum, and optionally
broaden it. Prepare `gofant.Inputs` once and reuse it for later targets.
The grid, loaded tables, and line catalogs are shared read-only. Keep
the opacity source open for the lifetime of your runs.

For a typical PFANT input set, load the grid and pass a filename opener
to `gofant.ReadPFANTRun`. The opener can use local files, an in-memory
filesystem, or remote readers.

```go
inputs, options, err := gofant.ReadPFANTRun(gofant.PFANTRunFiles{
	Open: openInput, Grid: grid.Grid(), LoadOpacity: grid.ReadOpacity,
})
if err != nil {
	return err
}
result, err := inputs.Run(ctx, options)
```

Here `grid` is an open `*pfantio.MOOGrid`. The loader closes readers
returned by `openInput`. The opener always supplies `main.dat` and
`absoru2.dat`. By default it also supplies `hmap.dat` for hydrogen,
`atoms.dat` and `partit.dat` for atomic lines, and `mollist.dat` or
`molecules.dat` for molecular lines. Atomic or molecular synthesis
also uses `abonds.dat` and, when available, `dissoc.dat`.
Return an error matching `fs.ErrNotExist` for absent optional files.
Without `mollist.dat` the loader opens `molecules.dat`, and without
`dissoc.dat` it fills the embedded dissociation template from
`abonds.dat`. Use `SkipHydrogen`, `SkipAtomic`, and `SkipMolecular`
to omit line sources and their catalogs.

Set the atmosphere target, synthesis wavelength span and interval width,
and the star's composition in `gofant.RunOptions`. The atmosphere target's
`FeH` selects a MARCS model. `Composition.AbundanceOffsetDex` scales the
supplied atomic abundances and molecular-equilibrium table. When using
`pfantio.ReadAtomicAbundances`, pass an offset of zero so the pipeline
applies the requested offset once. Omit a line catalog for a run without
that absorption source. Workers default to one and bound concurrency
within a run.

For depth-dependent microturbulence, set `QuadraticMicroturbulence` to
use PFANT's `--interp 2` mode. The pipeline samples the velocities
once for hydrogen, atomic, and molecular lines. Set
`HydrogenAbundanceDivisor` to override the `hydro2 --zph` value.
The default is 12, and this setting only affects hydrogen profiles.

If you have `abonds.dat` and no `dissoc.dat`, use PFANT's built-in
equilibrium template through `pfantio.ReadAbundancesAndDissociation`.

```go
abundances, table, err := pfantio.ReadAbundancesAndDissociation(abonds, nil)
if err != nil {
	return err
}
options.Composition.AbundancesPerHydrogen = abundances
options.Composition.Dissociation = &table
```

Pass a `dissoc.dat` reader as the second argument when you have a table.
The helper uses that table directly. The fallback requires the elements
in PFANT's template, including its `A` entry, and returns an error if an
entry is missing. It leaves the abundance offset for synthesis to apply.
GoFANT embeds the template. Pass an `io.Writer` to
`pfantio.ReadAbundancesAndDissociationWithAudit` to save the generated
`auto-dissoc.dat` audit file.

For an existing PFANT run, pass an `io.Reader` for `main.dat` to
`gofant.ReadPFANTRunOptions`. It reads the stellar parameters, wavelength
sampling, microturbulence, flux geometry, abundance offset, Gaussian
width, plot scales, and spectrum filename prefix. The prefix is
available as `options.PFANTOutput.FluxPrefix` for callers naming files.
It follows PFANT's wavelength rounding and accepts repeated values
such as `2*1.0` in list-directed records. Supply your
prepared datasets as usual, set the composition tables on the returned
options, and pass those options to `Inputs.Run`. A positive Gaussian
width enables broadening at the original spacing. To resample as well,
set `options.Broadening.StepAngstrom`. When the file specifies zero width,
set `options.Broadening` explicitly to request resampling.

### Resume from a saved atmosphere

Use `ReadPFANTPreparedAtmosphere` with an open `modeles.mod` reader and,
for MARCS opacity, its matching `modeles.opa` reader. Supply the hydrogen
map and an opener to reuse saved hydrogen profiles. The opener receives
the filenames from the map and can read from any source.

```go
prepared, err := gofant.ReadPFANTPreparedAtmosphere(gofant.PFANTAtmosphereFiles{
	Model: modelFile, Opacity: opacityFile, HydrogenMap: hmapFile,
	OpenHydrogenProfile: openProfile,
}, options.Span)
if err != nil {
	return err
}
options.Prepared = prepared
result, err := inputs.Run(ctx, options)
```

Set `options.Prepared` directly for an in-memory model. `Inputs.Grid`
and `Inputs.LoadOpacity` are unnecessary for either prepared workflow.
Omit the hydrogen map to generate profiles from `Inputs.HydrogenLines`.
An empty, non-nil `PreparedAtmosphere.HydrogenProfiles` disables hydrogen.
When loading from a nonempty hydrogen map, pass the widest wavelength
span you intend to use. A run can use a narrower span or a different step.
Reload the saved profiles to widen the span.
The same inputs work with `Inputs.WritePFANTSpectrumFiles`, which uses
the imported plot scales by default.

For generated hydrogen profiles, `ReadPFANTRunOptions` uses the
metallicity from `main.dat` even when the saved model has a different
metallicity. Set `HydrogenMetallicityDex` explicitly when building
options without `main.dat`. Standalone hydrogen calculations expose
the same setting through `hydrogen.ProfileOptions.MetallicityDex`.

### Spectrum output and broadening

The result contains a raw spectrum and, when requested, a broadened
spectrum. By default both use unscaled cgs flux or intensity per hertz.
Set `options.Broadening.FluxPerAngstrom` to convert the processed flux and
continuum to per angstrom. The pipeline resamples, converts, then
convolves. The raw spectrum retains its per-hertz units, and normalized
flux remains dimensionless. `result.Broadened.FluxPerAngstrom` reports
the output units. The in-memory handoffs retain full precision. For
comparisons that depend on PFANT file rounding, use the legacy adapters
and the reference harness.

## Run a hosted example

From the repository root, run any of PFANT's six bundled stellar setups.
The examples fetch inputs over HTTPS and print a spectrum summary to
standard output. The versioned example entries pin `main.dat`, the
shared inputs, and the composition tables. Each run opens the MARCS grid
by HTTP range and uses its header index. [Dataset manifest](https://data.mssr87.org/gofant/manifest.json)

| Setup | Command |
| --- | --- |
| Arcturus, including H-alpha | `go run ./examples arcturus` |
| Mu Leo | `go run ./examples mu-leo` |
| Sun, Asplund 2009 | `go run ./examples sun-asplund-2009` |
| Sun, Asplund 2009 with Grevesse carbon and Stephen oxygen | `go run ./examples sun-asplund-2009-c-grevesse-o-stephen` |
| Sun, Grevesse 1996 | `go run ./examples sun-grevesse-1996` |
| Sun, Grevesse 2015 | `go run ./examples sun-grevesse-2015` |

Mu Leo's stock metallicity is above the hosted grid's upper endpoint. The
example allows the endpoint for the atmosphere and uses the stock abundance
offset for synthesis, as with PFANT `innewmarcs --allow T`.
[Mu Leo reference comparison](pfant-comparisons.md#mu-leo)

All six examples set the worker limit to four and resample to twice the
original spacing. The Arcturus example also widens the stock span to
6400–6650 Å to include H-alpha and sets the Gaussian width to 0.3 Å.

For local inputs in your own Go program, pass open files to the same SDK
readers. See [Load a PFANT grid](#load-a-pfant-grid) for the local grid setup.

## Run a batch of targets

Use `inputs.RunBatch` when several spectra share a grid and catalogs.
Pass one `gofant.RunOptions` per spectrum. You can vary the atmosphere
target, composition, and wavelength span for each run.

```go
err := inputs.RunBatch(ctx, runs, gofant.BatchOptions{
	Workers: 8, ConcurrentTargets: 2,
}, func(index int, result gofant.Result) error {
	return saveSpectrum(index, result)
})
```

This runs up to two targets at a time and assigns up to four stage
workers to each target. Set `RunOptions.Workers` to zero to use the
assigned share, or give a positive value to cap that run further.
Set `ConcurrentTargets` to one to give each spectrum the whole budget
in turn. This is useful for a wide spectrum with many intervals, or to
limit peak memory. Leaving `ConcurrentTargets` at zero allows up to one
target per worker, which can keep more cores busy when each target has
only a few wavelength intervals. The zero-value batch options run
targets serially.

The callback receives complete spectra in input order. Save or consume
each result there to avoid keeping the whole batch in memory. Errors
stop delivery, and earlier delivered results remain available. When
running multiple targets, use an opacity loader and progress callbacks
that support concurrent calls. The result callback itself runs serially.

## Interpolate a model

Save this example as `/tmp/gofant-example.go`. It uses two synthetic
atmospheres that share a single optical-depth coordinate. The models are
ordered by metallicity, effective temperature, and then surface gravity.

```go
package main

import (
	"fmt"
	"log"

	"github.com/mssr87/gofant/atmosphere"
)

func modelAt(temperature, electronPressure float64) atmosphere.Model {
	return atmosphere.Model{
		Parameters: atmosphere.Parameters{
			TemperatureK:  temperature,
			LogGravityCGS: 4,
			FeH:           0,
		},
		Layers: []atmosphere.Layer{{
			HydrogenColumn:  1e10,
			Theta:            1,
			ElectronPressure: electronPressure,
			GasPressure:      100 * electronPressure,
			LogTauRoss:       -2,
		}},
	}
}

func main() {
	models := []atmosphere.Model{modelAt(5000, 1), modelAt(6000, 4)}
	target := atmosphere.Parameters{TemperatureK: 5500, LogGravityCGS: 4, FeH: 0}
	model, selection, err := atmosphere.Interpolate(models, target, atmosphere.Options{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%.0f K: electron pressure %.3g dyn/cm²\n",
		model.TemperatureK, model.Layers[0].ElectronPressure)
	fmt.Printf("Source model indices: %v\n", selection.Indices)
}
```

Run the example from the repository root.

```sh
go run /tmp/gofant-example.go
```

```text
5500 K: electron pressure 2 dyn/cm²
Source model indices: [0 0 1 1 0 0 1 1]
```

For repeated queries, prepare the same model slice once with
`atmosphere.NewGrid(models)` and call the resulting grid's
`Interpolate` method for each target. The prepared grid owns a copy of the
models and layers.

## Load a PFANT grid

Download the [MARCS grid v1.0.0](https://data.mssr87.org/gofant/marcs/grid/barbuy-pfant/v1.0.0/grid.moo)
and save it as `grid.moo` in the repository root. The download is 241 MiB
and Git ignores the repository-root `grid.moo`. Use `shasum -a 256 grid.moo` to verify it
against `marcs/grid/barbuy-pfant` version `v1.0.0` in the
[dataset manifest](https://data.mssr87.org/gofant/manifest.json).
See [dataset provenance](datasets.md) for the upstream sources.

Save this example as `/tmp/gofant-grid-example.go` and run
`go run /tmp/gofant-grid-example.go` from the repository root.

```go
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/pfantio"
)

func main() {
	f, err := os.Open("grid.moo")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		log.Fatal(err)
	}
	moo, err := pfantio.ReadMOOGrid(f, info.Size())
	if err != nil {
		log.Fatal(err)
	}
	target := atmosphere.Parameters{TemperatureK: 5777, LogGravityCGS: 4.44}
	model, opacity, _, err := moo.Grid().InterpolateWithOpacity(target, atmosphere.Options{}, moo.ReadOpacity)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%d atmosphere layers, %d opacity wavelengths\n",
		len(model.Layers), len(opacity.WavelengthsAngstrom))
}
```

The solar target yields 56 layers and 1,071 wavelengths. The loader reads
model headers up front and loads opacity only for selected records. Keep
the file open while interpolating with opacity. For models-only
`.mod` files, call `pfantio.ReadModelGrid` and pass the returned models
to `atmosphere.Interpolate` or `atmosphere.NewGrid`.

Use `pfantio.WriteModelASC` to export the interpolated atmosphere as
PFANT's `modeles.asc` for Turbospectrum. It uses PFANT's fixed 5000 Å
reference wavelength and 2 km/s export velocity.

### Load from another source

`ReadModelGrid` accepts any `io.Reader`, including an HTTP response body.
`ReadMOOGrid` accepts an `io.ReaderAt` and the size of its source in bytes.
For bytes already in memory, pass `bytes.NewReader(data)` and
`int64(len(data))`. Your existing `grid.moo` is sufficient for local and
HTTP sources. The companion index is an optional way to open a remote
grid faster.

For a remote grid, import `github.com/mssr87/gofant/httpio` and use a
versioned MARCS URL from the dataset manifest.

```go
source, err := httpio.OpenRange(ctx, client, gridURL)
if err != nil {
	return err
}
moo, err := pfantio.ReadMOOGrid(source, source.Size())
if err != nil {
	return err
}
model, opacity, selection, err := moo.Grid().InterpolateWithOpacity(
	target, atmosphere.Options{}, moo.ReadOpacity,
)
```

Keep `ctx` active for as long as the grid will load opacity. Supply an
HTTP client with a request timeout and any required authentication.
The source probes with a one-byte request and uses a strong HTTP ETag
to keep subsequent reads on the same object. The code above reads each
MARCS header separately. If you have a companion header index, pass its
reader to `pfantio.ReadMOOGridWithIndex` instead of `ReadMOOGrid`.
The published MARCS grid lists the optional file under `header_index`
in its manifest version entry.
[Dataset manifest](https://data.mssr87.org/gofant/manifest.json)

```go
moo, err := pfantio.ReadMOOGridWithIndex(source, source.Size(), source.ETag(), indexBody)
```

Here `indexBody` is a reader for the trusted index of the same grid
version. If it is hosted, check the status of its GET response and close
the body after opening the grid. The indexed path uses the initial probe
and the index to prepare the grid. Subsequent range requests fetch
selected opacity tables. Reuse the open grid for later targets.

For remote batches where targets share grid models, create an optional
loader with `loadOpacity := moo.CachedOpacityLoader(16 << 20)`. Use the
same loader for each interpolation or set `gofant.PFANTRunFiles.LoadOpacity`
to it. The budget is in bytes and limits retained encoded records.
Concurrent requests for the same model share one fetch, and each
result owns its decoded slices. Keep the loader with the open grid
version for as long as you want to reuse the records.
[Remote opacity cache benchmark](pfant-comparisons.md#remote-opacity-cache)

For sequential inputs such as the line catalogs, pass a normal HTTP GET
response body directly to the parser.
[Generate a header index](../reference/innewmarcs/README.md#generate-a-remote-grid-header-index)
[Remote grid comparison](pfant-comparisons.md#remote-marcs-grid-access)

Use `pfantio.WriteModel` or `pfantio.WriteOpacity` with an `io.Writer`
to encode the results.

## Calculate a hydrogen line profile

Load PFANT's `absoru2.dat` ionization table with
`pfantio.ReadIonizationTable` and its `hmap.dat` line catalog with
`pfantio.ReadHydrogenMap`. Git ignores downloaded copies of both files
at the repository root. The line-map reader accepts the stock catalog's
split `H5 8` filename as `H58`. Call `hydrogen.CalculateProfiles` with the
table, an atmosphere model, and the transitions from PFANT's line map.
Supply either one uniform microturbulence velocity in km/s or one velocity
per layer from the outermost layer inward. The calculation uses PFANT's
default abundance divisor unless you set `ProfileOptions.AbundanceDivisor`.
Profiles are calculated serially by default. Set `ProfileOptions.Workers`
to compute independent transitions concurrently while keeping output in the
requested order.

For example, given `model` and `table`, calculate solar H-alpha with
1 km/s microturbulence and write it to an open `io.Writer` named `out`.

```go
profiles, err := hydrogen.CalculateProfiles(model, table, []hydrogen.Transition{
	{LowerLevel: 2, UpperLevel: 3, CenterAngstrom: 6562.817, ExcitationEV: 10.199, C1: 2442.326},
}, hydrogen.ProfileOptions{MicroturbulenceKMS: []float64{1}})
if err != nil {
	return err
}
profile := profiles[0]
return pfantio.WriteHydrogenProfile(out, model, profile.WavelengthsAngstrom, profile.Depth)
```

To pass the file to PFANT, use the filename listed for the transition in
`hmap.dat`, such as `thalpha`. Each in-memory profile contains dimensionless
optical depths with wavelength varying fastest within each layer.

When constructing a model directly, use `atmosphere.Layer.HydrogenColumn`
for PFANT's hydrogen column depth coordinate. This field was named
`HydrogenDensity` in the earlier SDK. Neutral atomic hydrogen density is
the local concentration computed by `equilibrium.NeutralHydrogen`.

For PFANT input files, use `pfantio.ReadHydrogenConfig` for `main.dat`
and `pfantio.ReadHydrogenMap` for `hmap.dat`. Use the config's
`HydrogenLines` method to select map entries whose wings overlap the
wavelength interval, then pass their transition fields to
`hydrogen.CalculateProfiles`. Set `ProfileOptions.MetallicityDex` to
the `main.dat` metallicity when reproducing PFANT's hydrogen equilibrium
with a saved atmosphere. Use `pfantio.WriteHydrogenProfileWithParameters`
to print the `main.dat` parameters in the profile header. For a
depth-dependent velocity, use `hydrogen.SampleMicroturbulence`. Linear
interpolation is the PFANT default.

Use `hydrogen.CalculateProfilesWithFlux` to compute continuum opacity and
return continuum, line, and normalized fluxes alongside the profiles.
`FluxOptions` selects disk-integrated flux or intensity at a given position
on the disk. `BroadeningOptions.GriemImpact` enables the Griem correction
and `BroadeningOptions.DisableResonance` turns off resonance damping.

## Interpolate a batch with opacity

If you already have a prepared grid and a loader for its opacity tables,
call `grid.InterpolateOpacityBatch` with a list of targets. Zero or one
worker runs serially. Set `Workers` to opt into concurrent interpolation.

```go
err := grid.InterpolateOpacityBatch(ctx, targets,
	atmosphere.OpacityBatchOptions{Workers: 4},
	loadOpacity,
	func(i int, result atmosphere.OpacityResult) error {
		return saveResult(i, result.Model, result.Opacity)
	},
)
```

Here `loadOpacity` takes a model's zero-based grid index and returns its
opacity table. It must support concurrent calls when using multiple workers.
`saveResult` is your output callback. It runs in input order, once per
successful target, and can write or hand off each result as it arrives.
The batch stops on the first reported error or cancellation. Keeping every
emitted result in your callback increases memory with the batch size.

## Calculate a continuum spectrum

Use `synthesis.CalculateContinuum` with the model and opacity from
`InterpolateWithOpacity` and the table from `ReadIonizationTable`.

```go
spectrum, err := synthesis.CalculateContinuum(model, opacity, table,
	synthesis.Interval{StartAngstrom: 6550, EndAngstrom: 6570, StepAngstrom: 0.02},
	synthesis.FluxOptions{UseDiskPosition: true, Mu: 1},
)
```

The example requests disk-center intensity for a single interval. The
default options calculate disk-integrated flux. Results contain wavelengths
in Å and unscaled values per unit frequency in cgs. For a comparison with
PFANT's printed `flux.cont`, load its binary model with `ReadModelGrid`
and combine it with the corresponding text opacity file using
`ReadOpacity`, which supplies the same rounded pressures PFANT uses.
[Reproduce the continuum comparison](../reference/pfant/README.md#go-continuum-and-h-alpha-calculation)

## Synthesize a hydrogen line spectrum

Pass an optical depth profile from `hydrogen.CalculateProfiles` to
`synthesis.CalculateHydrogenSpectrum` with the matching atmosphere and
the same continuum inputs.

```go
spectrum, err := synthesis.CalculateHydrogenSpectrum(model, opacity, table,
	synthesis.Interval{StartAngstrom: 6550, EndAngstrom: 6570, StepAngstrom: 0.02},
	synthesis.FluxOptions{UseDiskPosition: true, Mu: 1},
	profile,
)
```

The result contains wavelengths, line flux, continuum flux, and their
ratio. To reproduce PFANT's file-based workflow, use
`pfantio.ReadHydrogenProfile` with the atmosphere's layer count. Assign
the returned wavelengths and depths to a `hydrogen.OpticalDepthProfile`
with the same layer count. The file reader preserves the values rounded
by the PFANT profile format.
[Reproduce the solar H-alpha comparison](../reference/pfant/README.md#go-continuum-and-h-alpha-calculation)

## Synthesize atomic absorption lines

Read PFANT's `atoms.dat`, `partit.dat`, and `abonds.dat` with
`pfantio.ReadAtomicTransitions`, `pfantio.ReadAtomicPartitions`, and
`pfantio.ReadAtomicAbundances`. Supply the abundance offset in dex when
reading the abundances, and pass your selected transitions in catalog
order. The synthesis interval includes contributions from line wings
whose centers lie just outside the window. Read `dissoc.dat` with
`pfantio.ReadDissociationTable` to synthesize carbon and oxygen lines.
Use the same abundance offset in dex for both tables.

```go
spectrum, err := synthesis.CalculateSpectrum(model, opacity, table,
	synthesis.Interval{StartAngstrom: 6550, EndAngstrom: 6570, StepAngstrom: 0.02},
	synthesis.SpectrumOptions{
		Flux: synthesis.FluxOptions{UseDiskPosition: true, Mu: 1},
		Atomic: &synthesis.AtomicOptions{
			Transitions:           transitions,
			Partitions:            partitions,
			AbundancesPerHydrogen: abundances,
			MicroturbulenceKMS:    []float64{1},
			Dissociation:          &dissociation,
			AbundanceOffsetDex:    abundanceOffsetDex,
		},
	},
)
```

Set `SpectrumOptions.Hydrogen` to a hydrogen optical-depth profile to
combine the line sources. The atomic calculation takes neutral and
singly ionized transitions with matching abundance and partition data.
For carbon and oxygen, synthesis uses the calculated partial pressures
from the dissociation table. A failed equilibrium solve returns an
error with the affected atmospheric layer. [Reproduce the full-catalog comparison](../reference/pfant/README.md#full-atomic-catalog)

Set `RunOptions.AtomicWingRadiusOverrideAngstrom` or
`synthesis.AtomicOptions.WingRadiusOverrideAngstrom` to apply the same
wing radius to every atomic line, as with PFANT `--zinf`. The override
can be smaller than PFANT's usual minimum for catalog radii.

## Synthesize molecular absorption

Read a PFANT molecular line file with `pfantio.ReadMolecularCatalog`.
For `mollist.dat`, use `pfantio.ReadMolecularCatalogList(list, openCatalog)`.
The opener resolves each name from the list and returns an `io.ReadCloser`.
The loader reads and closes each catalog in list order, skipping blank
lines and lines starting with `#`. It returns one species slice for
`Inputs.MolecularSpecies` or `synthesis.MolecularOptions.Species`.

When a run needs both catalogs, `pfantio.ReadLineCatalogs(atoms, molecules, 2)`
can parse the independent readers concurrently. Use a worker limit of zero
or one for serial loading. The returned transitions and species can be
shared read-only across runs.

Pass the returned electronic systems to `synthesis.CalculateSpectrum`
in `SpectrumOptions.Molecular` together with their equilibrium table and
microturbulence.

```go
spectrum, err := synthesis.CalculateSpectrum(model, opacity, table,
	synthesis.Interval{StartAngstrom: 5177, EndAngstrom: 5179, StepAngstrom: 0.02},
	synthesis.SpectrumOptions{
		Flux: synthesis.FluxOptions{UseDiskPosition: true, Mu: 1},
		Molecular: &synthesis.MolecularOptions{
			Species:            species,
			Dissociation:       &dissociation,
			AbundanceOffsetDex: abundanceOffsetDex,
			MicroturbulenceKMS: []float64{1},
		},
	},
)
```

Enable `SpectrumOptions.Atomic` to synthesize both sources together.
Use the same dissociation table and abundance offset when setting them
on both sources. The calculation shares the equilibrium solve across
absorption sources. [Reproduce the MgH comparison](../reference/pfant/README.md#mgh-molecular-absorption)

### Import molecular line lists

Use `pfantio.ImportKuruczMolecularCatalog`,
`pfantio.ImportHITRANMolecularCatalog`, or
`pfantio.ImportTurboSpectrumMolecularCatalog` to turn source line records
into a `molecular.Species`. Set the species constants, select the desired
isotope or system where applicable, and supply the constants for each
vibrational band in `pfantio.MolecularImportOptions`. Use
`molecular.VibrationalConstants.Band` to calculate the band terms from
lower-state constants and a supplied Franck–Condon factor.

The importers use source oscillator strengths or HITRAN Einstein A
coefficients. Older Kurucz records can use a caller-provided
`LineStrength` function. This function can also supply factors from a
Kovács calculation. The Go importers require supplied molecular
constants and factors. PyFANT's molecular database and full Kovács
toolbox remain available through the original companion software.
[PyFANT conversion reference](https://trevisanj.github.io/PFANT/convmol.html)

Pass the imported species to synthesis or save them with
`pfantio.WriteMolecularCatalog`. The output carries the data PFANT needs
for synthesis.

### Export PFANT molecular line diagnostics

Use `pfantio.WriteConvmol` with a PFANT molecular catalog, atmosphere,
and wavelength bounds. `ConvmolLogGF` writes the four oscillator-strength
diagnostics using the outermost layer's temperature. `ConvmolVALD3`
reproduces the pinned Fortran export, including its placeholder energies,
oscillator strengths and damping values.

## Synthesize a wavelength span in intervals

Use `synthesis.CalculateSpectrumRange` for a wide wavelength span. The
interval width must be a multiple of the sample spacing.

```go
spectrum, err := synthesis.CalculateSpectrumRange(model, opacity, table,
	synthesis.Interval{StartAngstrom: 6558, EndAngstrom: 6569, StepAngstrom: 0.02},
	4, options,
)
```

Each interval evaluates its own continuum endpoints. The result keeps
one sample per wavelength, using the next interval's value where
intervals meet, as PFANT's spectrum reader does.
[Reproduce the multi-interval comparison](../reference/pfant/README.md#multi-interval-synthesis)

### Select continuum opacity sources

The zero value of `synthesis.ContinuumOptions` uses calculated gas
opacity and MARCS scattering. Set `SpectrumOptions.Continuum` for
stage calls or `gofant.RunOptions.Continuum` for the full pipeline.

| PFANT setting | GoFANT option |
| --- | --- |
| `--abs T` with `--opa T` | `IncludeMARCSAbsorption: true` |
| `--sca F` | `DisableMARCSScattering: true` |
| `--absoru F` | `DisableCalculatedOpacity: true` |
| `--opa F --absoru T` | `DisableMARCSScattering: true`, leaving the other fields at zero |

When both MARCS terms are disabled, the pipeline can use a models-only
grid with no opacity loader. At least one continuum source must be
enabled, and the atmosphere must reach the optical depth needed for
the flux calculation. [Pinned PFANT comparison](pfant-comparisons.md#continuum-opacity-modes)

## Write PFANT spectrum files

For multiple hydrogen lines, set `SpectrumOptions.HydrogenProfiles`
to the profiles in catalog order. GoFANT sums their optical depths
before computing emergent flux.

Use `synthesis.CalculateSpectrumBlocks` to retain the legacy interval
boundaries, then pass those blocks to `pfantio.WriteSpectrumFiles` along
with a `pfantio.SpectrumFileHeader` containing the run metadata, the
original wavelength bounds, and the sampling step.

```go
blocks, err := synthesis.CalculateSpectrumBlocks(model, opacity, table, span, width, options)
if err != nil {
	return err
}
legacy := make([]pfantio.SpectrumBlock, len(blocks))
for i, block := range blocks {
	legacy[i] = pfantio.SpectrumBlock(block)
}
return pfantio.WriteSpectrumFiles(
	pfantio.SpectrumFileWriters{Line: spec, Continuum: cont, Normalized: norm},
	header, legacy,
)
```

Here `spec`, `cont`, and `norm` are open writers. The file writer applies
PFANT's 10⁵ scale to the two absolute flux columns. The original
`nulbad` accepts the resulting files.
[Reproduce the Balmer comparison](../reference/pfant/README.md#multiple-balmer-lines-and-legacy-spectrum-output)

### Stream spectrum files with bounded parallelism

Use `inputs.WritePFANTSpectrumFiles` with your prepared `gofant.Inputs`
and `gofant.RunOptions`. It builds the header from the run and the
interpolated atmosphere, and writes the raw synthesis intervals in order.
Supply any plot scales and the writers for the columns you want.

```go
options.Workers = 4
return inputs.WritePFANTSpectrumFiles(ctx, options, gofant.PFANTSpectrumOutput{
	Writers: pfantio.SpectrumFileWriters{Line: spec, Continuum: cont, Normalized: norm},
	PlotScaleX: 5,
	PlotScaleY: 1,
})
```

The files retain the PFANT scale and interval boundaries. If broadening
options are present, the helper uses their FWHM for the header. Call
`inputs.StreamSpectrumBlocks` to handle blocks yourself. Each callback
receives an owned raw block, its position, and the PFANT header. You
can pass the block to a `pfantio.SpectrumFileWriter` and collect its
samples in the same callback. To assemble the same uniform spectrum as
`Inputs.Run`, keep the later block's value at each shared endpoint.
Apply broadening to the assembled spectrum so the convolution spans
interval boundaries. Use `synthesis.StreamSpectrumBlocks` if you are
calling the synthesis stage directly.
Zero or one worker runs serially. The worker limit covers blocks still
being calculated and completed blocks awaiting delivery. A failed or
canceled run can leave partial files. The caller owns the writers.

Set `options.Progress` to receive the completed and total interval counts
before the first interval and after each successful interval. The callback
runs in wavelength order, including with multiple workers. To publish
`progress.txt`, write each snapshot to a fresh or truncated destination
with `pfantio.WriteProgress`.

After a successful grid interpolation, call
`pfantio.WriteInnewmarcsExplanation(out, selection, gridName, modelName)`
to write PFANT's `innewmarcs_explain.txt`. The writer converts the SDK's
zero-based grid indices to PFANT's one-based numbering.

## Broaden and resample a PFANT spectrum

Pass any one of the three legacy flux files through `pfantio` and the
`spectrum` package. The reader keeps the later sample at shared interval
boundaries.

```go
file, err := pfantio.ReadLegacySpectrum(in)
if err != nil {
	return err
}
result, err := spectrum.Process(file.Spectrum, spectrum.Options{
	StepAngstrom: 0.2,
	FWHMAngstrom: 0.3,
})
if err != nil {
	return err
}
return pfantio.WriteNulbadSpectrum(out, file, result)
```

Here `in` and `out` are an open reader and writer. Zero step keeps the
input spacing. Zero width skips broadening. Set `Workers` to allow
concurrent convolution on sufficiently large workloads. The default is
one worker. Set
`ConvertScaledFNuToFLambda` to convert the absolute values in
`flux.spec` or `flux.cont` from PFANT's scaled per-hertz units to
flux per angstrom, equivalent to `nulbad --flam T`. Leave it off for
`flux.norm`.

GoFANT follows PFANT's sample count when the step changes and returns an
error if that grid extends beyond the input. Gaussian broadening
keeps only wavelengths with full kernel support. The output preserves
the legacy headers and writes each wavelength and value as round-trip
decimal text.

## Run the MARCS grid comparison

With Docker available and the [MARCS grid](#load-a-pfant-grid) in place,
run the comparison from the repository root.

```sh
sh reference/innewmarcs/check-local.sh
```

This compares GoFANT with pinned PFANT for model and opacity output. The
ordinary `go test ./...` suite uses checked-in synthetic fixtures.
[Reference details](../reference/innewmarcs/README.md#local-marcs-grid-validation)
