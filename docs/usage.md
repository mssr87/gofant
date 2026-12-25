# Using GoFANT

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

### Load from another source

`ReadModelGrid` accepts any `io.Reader`, including an HTTP response body.
`ReadMOOGrid` accepts an `io.ReaderAt` and the size of its source in bytes.
For bytes already in memory, pass `bytes.NewReader(data)` and
`int64(len(data))`. A separate HTTP range reader can implement the same
interface for lazy remote reads. The caller supplies and manages the
source, including any authentication or caching. There is no plugin
registration step.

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
`HydrogenLines` method to select transitions whose wings overlap the
wavelength interval. To reproduce PFANT when the config and atmosphere
metadata differ, copy the config's `Parameters` onto the model before
calculating and writing profiles. Use `hydrogen.SampleMicroturbulence`
for a depth-dependent velocity. Linear interpolation is the PFANT default.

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

## Run the MARCS grid comparison

With Docker available and the [MARCS grid](#load-a-pfant-grid) in place,
run the comparison from the repository root.

```sh
sh reference/innewmarcs/check-local.sh
```

This compares GoFANT with pinned PFANT for model and opacity output. The
ordinary `go test ./...` suite uses checked-in synthetic fixtures.
[Reference details](../reference/innewmarcs/README.md#local-marcs-grid-validation)
