package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/spf13/cobra"

	"sieve-filter/internal/config"
	"sieve-filter/internal/core"
	"sieve-filter/internal/plugins"
	"sieve-filter/internal/storage"
)

type App struct {
	cfg      core.AppConfig
	registry *plugins.Registry
	store    *storage.Store
}

type rateOptions struct {
	scorer    string
	dataset   string
	modelPath string
	inputPath string
	threshold uint
}

type filterOptions struct {
	scorer    string
	dataset   string
	modelPath string
	inputPath string
	threshold uint
	batchSize int
	keptOnly  bool
}

type ingestOptions struct {
	dataset   string
	inputPath string
	label     string
	score     int
	tags      string
}

type trainOptions struct {
	scorer  string
	dataset string
	split   float64
	seed    int64
}

type evalOptions struct {
	scorer    string
	dataset   string
	modelPath string
	inputPath string
	threshold uint
}

func Run(ctx context.Context, args []string) error {
	cfg, paths, err := config.Load()
	if err != nil {
		return err
	}

	registry, err := plugins.NewRegistry(cfg, paths)
	if err != nil {
		return err
	}

	app := &App{
		cfg:      cfg,
		registry: registry,
		store:    storage.New(paths),
	}

	root := app.newRootCmd()
	root.SetArgs(args)
	root.SetIn(os.Stdin)
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)
	root.SilenceUsage = true
	root.SilenceErrors = true
	return root.ExecuteContext(ctx)
}

func (app *App) newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "sieve-filter",
		Short: "Score and filter text with scorer plugins",
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	root.CompletionOptions.DisableDefaultCmd = true

	root.AddCommand(
		app.newRateCmd(),
		app.newFilterCmd(),
		app.newScorersCmd(),
		app.newIngestCmd(),
		app.newFeedbackCmd(),
		app.newTrainCmd(),
		app.newEvalCmd(),
	)

	return root
}

func (app *App) newRateCmd() *cobra.Command {
	opts := rateOptions{}
	cmd := &cobra.Command{
		Use:   "rate",
		Short: "Score one content item from stdin or --input",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.runRate(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout(), opts)
		},
	}

	cmd.Flags().StringVar(&opts.scorer, "scorer", "", "scorer to use")
	cmd.Flags().StringVar(&opts.dataset, "dataset", app.cfg.DefaultDataset, "dataset label")
	cmd.Flags().StringVar(&opts.modelPath, "model", "", "model artifact path")
	cmd.Flags().StringVar(&opts.inputPath, "input", "", "input text file")
	cmd.Flags().UintVar(&opts.threshold, "threshold", uint(app.cfg.DefaultThreshold), "keep threshold")
	return cmd
}

func (app *App) newFilterCmd() *cobra.Command {
	opts := filterOptions{}
	cmd := &cobra.Command{
		Use:   "filter",
		Short: "Score JSONL/plain-text input and emit keep/drop decisions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.runFilter(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout(), opts)
		},
	}

	cmd.Flags().StringVar(&opts.scorer, "scorer", "", "scorer to use")
	cmd.Flags().StringVar(&opts.dataset, "dataset", app.cfg.DefaultDataset, "dataset label")
	cmd.Flags().StringVar(&opts.modelPath, "model", "", "model artifact path")
	cmd.Flags().StringVar(&opts.inputPath, "input", "", "input JSONL or plain-text file")
	cmd.Flags().UintVar(&opts.threshold, "threshold", uint(app.cfg.DefaultThreshold), "keep threshold")
	cmd.Flags().IntVar(&opts.batchSize, "batch-size", app.cfg.BatchSize, "plugin batch size")
	cmd.Flags().BoolVar(&opts.keptOnly, "kept-only", false, "only emit kept items")
	return cmd
}

func (app *App) newScorersCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "scorers",
		Short: "Inspect available scorer plugins",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.listScorers(cmd.OutOrStdout())
		},
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List discovered scorer plugins",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.listScorers(cmd.OutOrStdout())
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "describe <name>",
		Short: "Describe a scorer plugin",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			description, err := app.registry.Describe(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return writeJSON(cmd.OutOrStdout(), description)
		},
	})

	return cmd
}

func (app *App) newIngestCmd() *cobra.Command {
	opts := ingestOptions{}
	cmd := &cobra.Command{
		Use:   "ingest",
		Short: "Append records into a dataset",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.runIngest(cmd.InOrStdin(), cmd.OutOrStdout(), opts)
		},
	}

	cmd.Flags().StringVar(&opts.dataset, "dataset", app.cfg.DefaultDataset, "dataset label")
	cmd.Flags().StringVar(&opts.inputPath, "input", "", "input JSONL or plain-text file")
	cmd.Flags().StringVar(&opts.label, "label", "", "optional label: good or bad")
	cmd.Flags().IntVar(&opts.score, "score", -1, "optional target score (0-65535)")
	cmd.Flags().StringVar(&opts.tags, "tags", "", "comma-separated tags")
	return cmd
}

func (app *App) newFeedbackCmd() *cobra.Command {
	opts := ingestOptions{}
	cmd := &cobra.Command{
		Use:   "feedback",
		Short: "Append labeled feedback records into a dataset",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.runFeedback(cmd.InOrStdin(), cmd.OutOrStdout(), opts)
		},
	}

	cmd.Flags().StringVar(&opts.dataset, "dataset", app.cfg.DefaultDataset, "dataset label")
	cmd.Flags().StringVar(&opts.inputPath, "input", "", "input JSONL or plain-text file")
	cmd.Flags().StringVar(&opts.label, "label", "", "label: good or bad")
	cmd.Flags().IntVar(&opts.score, "score", -1, "optional target score (0-65535)")
	cmd.Flags().StringVar(&opts.tags, "tags", "", "comma-separated tags")
	return cmd
}

func (app *App) newTrainCmd() *cobra.Command {
	opts := trainOptions{}
	cmd := &cobra.Command{
		Use:   "train",
		Short: "Train a scorer on labeled records",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.runTrain(cmd.Context(), cmd.OutOrStdout(), opts)
		},
	}

	cmd.Flags().StringVar(&opts.scorer, "scorer", "", "scorer to train")
	cmd.Flags().StringVar(&opts.dataset, "dataset", app.cfg.DefaultDataset, "dataset label")
	cmd.Flags().Float64Var(&opts.split, "split", app.cfg.TrainSplit, "train split fraction")
	cmd.Flags().Int64Var(&opts.seed, "seed", app.cfg.Seed, "shuffle seed")
	return cmd
}

func (app *App) newEvalCmd() *cobra.Command {
	opts := evalOptions{}
	cmd := &cobra.Command{
		Use:   "eval",
		Short: "Evaluate a scorer model on a saved or supplied dataset",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.runEval(cmd.Context(), cmd.OutOrStdout(), opts)
		},
	}

	cmd.Flags().StringVar(&opts.scorer, "scorer", "", "scorer to evaluate")
	cmd.Flags().StringVar(&opts.dataset, "dataset", app.cfg.DefaultDataset, "dataset label")
	cmd.Flags().StringVar(&opts.modelPath, "model", "", "model artifact path")
	cmd.Flags().StringVar(&opts.inputPath, "input", "", "evaluation dataset JSONL path")
	cmd.Flags().UintVar(&opts.threshold, "threshold", uint(app.cfg.DefaultThreshold), "keep threshold")
	return cmd
}

func (app *App) runRate(ctx context.Context, stdin io.Reader, stdout io.Writer, opts rateOptions) error {
	if opts.scorer == "" {
		return fmt.Errorf("rate requires --scorer")
	}
	thresholdValue, err := validateThreshold(opts.threshold)
	if err != nil {
		return err
	}

	content, err := readTextFrom(opts.inputPath, stdin)
	if err != nil {
		return err
	}

	modelPathValue, pluginVersion, err := resolveModelPath(opts.scorer, opts.dataset, opts.modelPath, app.registry, app.store)
	if err != nil {
		return err
	}

	results, err := app.registry.ScoreBatch(ctx, opts.scorer, []core.PluginScoreItem{{
		ID:      core.NewID("score"),
		Dataset: opts.dataset,
		Content: content,
	}}, modelPathValue)
	if err != nil {
		return err
	}

	result := results[0]
	payload := core.RatedRecord{
		ID:            result.ID,
		Dataset:       opts.dataset,
		Scorer:        opts.scorer,
		Score:         result.Score,
		Threshold:     thresholdValue,
		Keep:          result.Score >= thresholdValue,
		Explanation:   result.Explanation,
		Content:       content,
		ModelPath:     modelPathValue,
		PluginVersion: pluginVersion,
	}

	if err := writeJSON(stdout, payload); err != nil {
		return err
	}
	return app.store.AppendLog("score", map[string]any{
		"timestamp":      time.Now().UTC(),
		"scorer":         opts.scorer,
		"dataset":        opts.dataset,
		"threshold":      thresholdValue,
		"score":          result.Score,
		"keep":           payload.Keep,
		"content_hash":   storage.ContentHash(content),
		"plugin_version": pluginVersion,
		"model_path":     modelPathValue,
	})
}

func (app *App) runFilter(ctx context.Context, stdin io.Reader, stdout io.Writer, opts filterOptions) error {
	if opts.scorer == "" {
		return fmt.Errorf("filter requires --scorer")
	}
	if opts.batchSize <= 0 {
		return fmt.Errorf("--batch-size must be greater than zero")
	}
	thresholdValue, err := validateThreshold(opts.threshold)
	if err != nil {
		return err
	}

	records, err := readRecordsFrom(opts.inputPath, stdin, opts.dataset, nil, "", nil, "")
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return fmt.Errorf("no records to filter")
	}

	modelPathValue, pluginVersion, err := resolveModelPath(opts.scorer, opts.dataset, opts.modelPath, app.registry, app.store)
	if err != nil {
		return err
	}

	encoder := json.NewEncoder(stdout)
	for start := 0; start < len(records); start += opts.batchSize {
		end := start + opts.batchSize
		if end > len(records) {
			end = len(records)
		}

		items := make([]core.PluginScoreItem, 0, end-start)
		for _, record := range records[start:end] {
			items = append(items, core.PluginScoreItem{
				ID:      record.ID,
				Dataset: record.Dataset,
				Content: record.Content,
				Tags:    record.Tags,
			})
		}

		results, err := app.registry.ScoreBatch(ctx, opts.scorer, items, modelPathValue)
		if err != nil {
			return err
		}

		resultsByID := make(map[string]core.PluginScoreResult, len(results))
		for _, result := range results {
			resultsByID[result.ID] = result
		}

		for _, record := range records[start:end] {
			result, ok := resultsByID[record.ID]
			if !ok {
				return fmt.Errorf("scorer %q did not return a result for record %q", opts.scorer, record.ID)
			}
			payload := core.RatedRecord{
				ID:            record.ID,
				Dataset:       record.Dataset,
				Scorer:        opts.scorer,
				Score:         result.Score,
				Threshold:     thresholdValue,
				Keep:          result.Score >= thresholdValue,
				Explanation:   result.Explanation,
				Content:       record.Content,
				ModelPath:     modelPathValue,
				PluginVersion: pluginVersion,
			}
			if opts.keptOnly && !payload.Keep {
				continue
			}
			if err := encoder.Encode(payload); err != nil {
				return err
			}
			if err := app.store.AppendLog("score", map[string]any{
				"timestamp":      time.Now().UTC(),
				"scorer":         opts.scorer,
				"dataset":        record.Dataset,
				"threshold":      thresholdValue,
				"score":          result.Score,
				"keep":           payload.Keep,
				"content_hash":   storage.ContentHash(record.Content),
				"plugin_version": pluginVersion,
				"model_path":     modelPathValue,
			}); err != nil {
				return err
			}
		}
	}

	return nil
}

func (app *App) listScorers(stdout io.Writer) error {
	manifests := app.registry.List()
	sort.Slice(manifests, func(i, j int) bool {
		return manifests[i].Name < manifests[j].Name
	})
	return writeJSON(stdout, manifests)
}

func (app *App) runIngest(stdin io.Reader, stdout io.Writer, opts ingestOptions) error {
	targetScore, err := parseOptionalScore(opts.score)
	if err != nil {
		return err
	}
	normalizedLabel, err := parseOptionalLabel(opts.label)
	if err != nil {
		return err
	}

	records, err := readRecordsFrom(opts.inputPath, stdin, opts.dataset, parseTags(opts.tags), normalizedLabel, targetScore, "ingest")
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return fmt.Errorf("no records to ingest")
	}

	for _, record := range records {
		if err := app.store.AppendDatasetRecord(record, false); err != nil {
			return err
		}
	}

	summary := map[string]any{
		"dataset":  opts.dataset,
		"ingested": len(records),
	}
	if err := writeJSON(stdout, summary); err != nil {
		return err
	}
	return app.store.AppendLog("ingest", map[string]any{
		"timestamp": time.Now().UTC(),
		"dataset":   opts.dataset,
		"count":     len(records),
	})
}

func (app *App) runFeedback(stdin io.Reader, stdout io.Writer, opts ingestOptions) error {
	targetScore, err := parseOptionalScore(opts.score)
	if err != nil {
		return err
	}
	normalizedLabel, err := parseOptionalLabel(opts.label)
	if err != nil {
		return err
	}
	if normalizedLabel == "" && targetScore == nil {
		return fmt.Errorf("feedback requires --label or --score")
	}

	records, err := readRecordsFrom(opts.inputPath, stdin, opts.dataset, parseTags(opts.tags), normalizedLabel, targetScore, "feedback")
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return fmt.Errorf("no feedback records provided")
	}

	for _, record := range records {
		if err := app.store.AppendDatasetRecord(record, true); err != nil {
			return err
		}
	}

	summary := map[string]any{
		"dataset":  opts.dataset,
		"recorded": len(records),
	}
	if err := writeJSON(stdout, summary); err != nil {
		return err
	}
	return app.store.AppendLog("feedback", map[string]any{
		"timestamp": time.Now().UTC(),
		"dataset":   opts.dataset,
		"count":     len(records),
	})
}

func (app *App) runTrain(ctx context.Context, stdout io.Writer, opts trainOptions) error {
	if opts.scorer == "" {
		return fmt.Errorf("train requires --scorer")
	}
	if opts.split <= 0 || opts.split >= 1 {
		return fmt.Errorf("--split must be between 0 and 1")
	}

	records, err := app.store.LoadLabeledRecords(opts.dataset)
	if err != nil {
		return err
	}
	if len(records) < 2 {
		return fmt.Errorf("need at least 2 labeled records to train")
	}
	if err := ensureBinaryLabels(records); err != nil {
		return err
	}

	shuffled := append([]core.ContentRecord(nil), records...)
	random := rand.New(rand.NewSource(opts.seed))
	random.Shuffle(len(shuffled), func(i, j int) {
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	})

	trainCount := int(math.Round(float64(len(shuffled)) * opts.split))
	if trainCount < 1 {
		trainCount = 1
	}
	if trainCount >= len(shuffled) {
		trainCount = len(shuffled) - 1
	}
	trainRecords := shuffled[:trainCount]
	testRecords := shuffled[trainCount:]

	runID, artifactDir, err := app.store.CreateModelRunDir(opts.scorer, opts.dataset)
	if err != nil {
		return err
	}
	trainPath := filepath.Join(artifactDir, "train.jsonl")
	testPath := filepath.Join(artifactDir, "test.jsonl")
	if err := app.store.WriteJSONL(trainPath, trainRecords); err != nil {
		return err
	}
	if err := app.store.WriteJSONL(testPath, testRecords); err != nil {
		return err
	}

	response, err := app.registry.Train(ctx, opts.scorer, opts.dataset, trainPath, testPath, artifactDir)
	if err != nil {
		return err
	}

	manifest, err := app.registry.Manifest(opts.scorer)
	if err != nil {
		return err
	}

	modelManifest := core.ModelManifest{
		ID:            runID,
		Scorer:        opts.scorer,
		Dataset:       opts.dataset,
		CreatedAt:     time.Now().UTC(),
		PluginVersion: manifest.Version,
		ArtifactDir:   artifactDir,
		ModelPath:     response.ModelPath,
		TrainPath:     trainPath,
		TestPath:      testPath,
		TrainCount:    len(trainRecords),
		TestCount:     len(testRecords),
		Metrics:       response.Metrics,
	}
	if err := app.store.SaveModelManifest(modelManifest); err != nil {
		return err
	}

	if err := writeJSON(stdout, modelManifest); err != nil {
		return err
	}
	return app.store.AppendLog("train", map[string]any{
		"timestamp":  modelManifest.CreatedAt,
		"scorer":     opts.scorer,
		"dataset":    opts.dataset,
		"train_path": trainPath,
		"test_path":  testPath,
		"model_path": response.ModelPath,
		"metrics":    response.Metrics,
	})
}

func (app *App) runEval(ctx context.Context, stdout io.Writer, opts evalOptions) error {
	if opts.scorer == "" {
		return fmt.Errorf("eval requires --scorer")
	}
	thresholdValue, err := validateThreshold(opts.threshold)
	if err != nil {
		return err
	}

	manifest, err := app.registry.Manifest(opts.scorer)
	if err != nil {
		return err
	}

	modelPathValue := opts.modelPath
	evalInputPath := opts.inputPath
	if manifest.RequiresModel && modelPathValue == "" {
		modelManifest, err := app.store.LatestModelManifest(opts.scorer, opts.dataset)
		if err != nil {
			if errors.Is(err, storage.ErrModelNotFound) {
				return fmt.Errorf("no model found for scorer %q and dataset %q", opts.scorer, opts.dataset)
			}
			return err
		}
		modelPathValue = modelManifest.ModelPath
		if evalInputPath == "" {
			evalInputPath = modelManifest.TestPath
		}
	}
	if evalInputPath == "" {
		return fmt.Errorf("eval requires --input or a saved test split from a trained model")
	}

	response, err := app.registry.Eval(ctx, opts.scorer, opts.dataset, evalInputPath, modelPathValue, thresholdValue)
	if err != nil {
		return err
	}

	payload := map[string]any{
		"scorer":     opts.scorer,
		"dataset":    opts.dataset,
		"model_path": modelPathValue,
		"input_path": evalInputPath,
		"metrics":    response.Metrics,
	}
	if err := writeJSON(stdout, payload); err != nil {
		return err
	}
	return app.store.AppendLog("eval", map[string]any{
		"timestamp":  time.Now().UTC(),
		"scorer":     opts.scorer,
		"dataset":    opts.dataset,
		"model_path": modelPathValue,
		"input_path": evalInputPath,
		"metrics":    response.Metrics,
	})
}

func resolveModelPath(scorer, dataset, requestedPath string, registry *plugins.Registry, store *storage.Store) (string, string, error) {
	manifest, err := registry.Manifest(scorer)
	if err != nil {
		return "", "", err
	}
	if !manifest.RequiresModel {
		return "", manifest.Version, nil
	}
	if requestedPath != "" {
		return requestedPath, manifest.Version, nil
	}
	modelManifest, err := store.LatestModelManifest(scorer, dataset)
	if err != nil {
		if errors.Is(err, storage.ErrModelNotFound) {
			return "", "", fmt.Errorf("no model found for scorer %q and dataset %q; run train first or pass --model", scorer, dataset)
		}
		return "", "", err
	}
	return modelManifest.ModelPath, manifest.Version, nil
}

func parseOptionalScore(value int) (*uint16, error) {
	if value < 0 {
		return nil, nil
	}
	if value > math.MaxUint16 {
		return nil, fmt.Errorf("--score must be between 0 and 65535")
	}
	score := uint16(value)
	return &score, nil
}

func parseOptionalLabel(label string) (string, error) {
	if label == "" {
		return "", nil
	}
	normalized := core.NormalizeLabel(label)
	if normalized == "" {
		return "", fmt.Errorf("--label must be good or bad")
	}
	return normalized, nil
}

func validateThreshold(value uint) (uint16, error) {
	if value > math.MaxUint16 {
		return 0, fmt.Errorf("--threshold must be between 0 and 65535")
	}
	return uint16(value), nil
}

func ensureBinaryLabels(records []core.ContentRecord) error {
	var goodCount int
	var badCount int
	for _, record := range records {
		score, ok := record.EffectiveTargetScore()
		if !ok {
			continue
		}
		if score >= 32768 {
			goodCount++
		} else {
			badCount++
		}
	}
	if goodCount == 0 || badCount == 0 {
		return fmt.Errorf("need at least one good and one bad labeled record to train")
	}
	return nil
}

func writeJSON(writer io.Writer, payload any) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	return encoder.Encode(payload)
}
