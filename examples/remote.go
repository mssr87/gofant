// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"

	"github.com/mssr87/gofant/httpio"
	"github.com/mssr87/gofant/pfantio"
)

const (
	manifestURL = "https://data.mssr87.org/gofant/manifest.json"
	version     = "v1.0.0"
)

type artifact struct {
	URL         string
	Size        int64
	Inputs      map[string]string
	HeaderIndex *artifact `json:"header_index"`
}

type remoteInputs struct {
	ctx    context.Context
	client *http.Client
	files  map[string]artifact
}

func resolve(ctx context.Context, client *http.Client, dataset string) (remoteInputs, error) {
	body, err := get(ctx, client, manifestURL)
	if err != nil {
		return remoteInputs{}, err
	}
	defer body.Close()
	var manifest map[string]map[string]artifact
	if err := json.NewDecoder(body).Decode(&manifest); err != nil {
		return remoteInputs{}, fmt.Errorf("decode dataset manifest: %w", err)
	}

	setup := manifest["examples/"+dataset][version]
	if setup.URL == "" || len(setup.Inputs) == 0 {
		return remoteInputs{}, fmt.Errorf("manifest has no main.dat or inputs for examples/%s %s", dataset, version)
	}
	files := map[string]artifact{"main.dat": setup}
	for name, key := range map[string]string{
		"grid.moo":      "marcs/grid/barbuy-pfant",
		"absoru2.dat":   "hydrogen/ionization/pfant",
		"hmap.dat":      "hydrogen/line-catalog/pfant",
		"atoms.dat":     "atomic/line-catalog/pfant",
		"partit.dat":    "atomic/partition-functions/pfant",
		"molecules.dat": "molecular/line-catalog/pfant",
		"abonds.dat":    "composition/abundances/" + dataset,
		"dissoc.dat":    "composition/dissociation/" + dataset,
	} {
		pin := setup.Inputs[key]
		file := manifest[key][pin]
		if file.URL == "" {
			return remoteInputs{}, fmt.Errorf("manifest has no URL for %s %q", key, pin)
		}
		files[name] = file
	}
	return remoteInputs{ctx: ctx, client: client, files: files}, nil
}

func (r remoteInputs) open(name string) (io.ReadCloser, error) {
	file, ok := r.files[name]
	if !ok {
		return nil, fmt.Errorf("%s: %w", name, fs.ErrNotExist)
	}
	return get(r.ctx, r.client, file.URL)
}

func (r remoteInputs) openGrid() (*pfantio.MOOGrid, error) {
	file := r.files["grid.moo"]
	source, err := httpio.OpenRange(r.ctx, r.client, file.URL)
	if err != nil {
		return nil, err
	}
	if source.Size() != file.Size {
		return nil, fmt.Errorf("MARCS grid size %d differs from manifest size %d", source.Size(), file.Size)
	}
	if file.HeaderIndex == nil {
		return pfantio.ReadMOOGrid(source, source.Size())
	}
	index, err := get(r.ctx, r.client, file.HeaderIndex.URL)
	if err != nil {
		return nil, err
	}
	defer index.Close()
	return pfantio.ReadMOOGridWithIndex(source, source.Size(), source.ETag(), index)
}

func get(ctx context.Context, client *http.Client, address string) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", address, response.Status)
	}
	return response.Body, nil
}
