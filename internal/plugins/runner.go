package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"

	"sieve-filter/internal/config"
	"sieve-filter/internal/core"
)

type Registry struct {
	cfg       core.AppConfig
	manifests map[string]core.PluginManifest
}

func NewRegistry(cfg core.AppConfig, paths config.Paths) (*Registry, error) {
	if err := EnsureBundledPlugins(paths); err != nil {
		return nil, err
	}
	manifests, err := Discover(paths)
	if err != nil {
		return nil, err
	}
	registry := &Registry{
		cfg:       cfg,
		manifests: make(map[string]core.PluginManifest, len(manifests)),
	}
	for _, manifest := range manifests {
		registry.manifests[manifest.Name] = manifest
	}
	return registry, nil
}

func (registry *Registry) List() []core.PluginManifest {
	items := make([]core.PluginManifest, 0, len(registry.manifests))
	for _, manifest := range registry.manifests {
		items = append(items, manifest)
	}
	return items
}

func (registry *Registry) Manifest(name string) (core.PluginManifest, error) {
	manifest, ok := registry.manifests[name]
	if !ok {
		return core.PluginManifest{}, fmt.Errorf("unknown scorer %q", name)
	}
	return manifest, nil
}

func (registry *Registry) ScoreBatch(ctx context.Context, name string, items []core.PluginScoreItem, modelPath string) ([]core.PluginScoreResult, error) {
	manifest, err := registry.Manifest(name)
	if err != nil {
		return nil, err
	}
	if !manifest.SupportsOp("score_batch") {
		return nil, fmt.Errorf("scorer %q does not support score_batch", name)
	}
	response, err := registry.run(ctx, manifest, core.PluginRequest{
		Op:        "score_batch",
		Items:     items,
		ModelPath: modelPath,
	})
	if err != nil {
		return nil, err
	}
	if len(response.Results) == 0 {
		return nil, fmt.Errorf("scorer %q returned no score results", name)
	}
	return response.Results, nil
}

func (registry *Registry) Train(ctx context.Context, name, dataset, trainPath, testPath, outputDir string) (core.PluginResponse, error) {
	manifest, err := registry.Manifest(name)
	if err != nil {
		return core.PluginResponse{}, err
	}
	if !manifest.SupportsOp("train") {
		return core.PluginResponse{}, fmt.Errorf("scorer %q does not support train", name)
	}
	return registry.run(ctx, manifest, core.PluginRequest{
		Op:        "train",
		Dataset:   dataset,
		TrainPath: trainPath,
		TestPath:  testPath,
		OutputDir: outputDir,
	})
}

func (registry *Registry) Describe(ctx context.Context, name string) (core.PluginResponse, error) {
	manifest, err := registry.Manifest(name)
	if err != nil {
		return core.PluginResponse{}, err
	}
	if !manifest.SupportsOp("describe") {
		return core.PluginResponse{
			Name:          manifest.Name,
			Version:       manifest.Version,
			Description:   manifest.Description,
			Supports:      append([]string(nil), manifest.Supports...),
			RequiresModel: manifest.RequiresModel,
			Tags:          append([]string(nil), manifest.Tags...),
		}, nil
	}
	return registry.run(ctx, manifest, core.PluginRequest{Op: "describe"})
}

func (registry *Registry) Eval(ctx context.Context, name, dataset, inputPath, modelPath string, threshold uint16) (core.PluginResponse, error) {
	manifest, err := registry.Manifest(name)
	if err != nil {
		return core.PluginResponse{}, err
	}
	if !manifest.SupportsOp("eval") {
		return core.PluginResponse{}, fmt.Errorf("scorer %q does not support eval", name)
	}
	return registry.run(ctx, manifest, core.PluginRequest{
		Op:        "eval",
		Dataset:   dataset,
		InputPath: inputPath,
		ModelPath: modelPath,
		Threshold: &threshold,
	})
}

func (registry *Registry) run(ctx context.Context, manifest core.PluginManifest, request core.PluginRequest) (core.PluginResponse, error) {
	if len(manifest.Entrypoint) == 0 {
		return core.PluginResponse{}, fmt.Errorf("scorer %q has no entrypoint", manifest.Name)
	}

	payload, err := json.Marshal(request)
	if err != nil {
		return core.PluginResponse{}, err
	}

	timeout := time.Duration(registry.cfg.PluginTimeoutMS) * time.Millisecond
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	command := exec.CommandContext(runCtx, manifest.Entrypoint[0], manifest.Entrypoint[1:]...)
	command.Dir = manifest.Directory
	command.Stdin = bytes.NewReader(payload)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr

	if err := command.Run(); err != nil {
		if runCtx.Err() == context.DeadlineExceeded {
			return core.PluginResponse{}, fmt.Errorf("scorer %q timed out after %s", manifest.Name, timeout)
		}
		if stderr.Len() > 0 {
			return core.PluginResponse{}, fmt.Errorf("scorer %q failed: %s", manifest.Name, bytes.TrimSpace(stderr.Bytes()))
		}
		return core.PluginResponse{}, fmt.Errorf("scorer %q failed: %w", manifest.Name, err)
	}

	var response core.PluginResponse
	if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
		return core.PluginResponse{}, fmt.Errorf("decode scorer %q response: %w", manifest.Name, err)
	}
	if response.Error != "" {
		return core.PluginResponse{}, fmt.Errorf("scorer %q returned error: %s", manifest.Name, response.Error)
	}
	return response, nil
}
