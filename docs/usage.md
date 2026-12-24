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

## Run the MARCS grid comparison

Download the [MARCS grid v1.0.0](https://data.mssr87.org/gofant/marcs/v1.0.0/grid.moo)
and save it as `grid.moo` in the repository root. The download is 241 MiB
and Git ignores `.moo` files. Use `shasum -a 256 grid.moo` to verify it
against the [dataset manifest](https://data.mssr87.org/gofant/manifest.json).

With Docker available, run the comparison from the repository root.

```sh
sh reference/innewmarcs/check-local.sh
```

This compares GoFANT with pinned PFANT for model and opacity output. The
ordinary `go test ./...` suite uses checked-in synthetic fixtures.
[Reference details](../reference/innewmarcs/README.md#local-marcs-grid-validation)
