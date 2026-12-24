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
			HydrogenDensity:  1e10,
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

Download the [MARCS grid v1.0.0](https://data.mssr87.org/gofant/marcs/v1.0.0/grid.moo)
and save it as `grid.moo` in the repository root. The download is 241 MiB
and Git ignores `.moo` files. Use `shasum -a 256 grid.moo` to verify it
against the [dataset manifest](https://data.mssr87.org/gofant/manifest.json).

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
