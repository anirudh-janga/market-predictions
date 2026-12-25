// Package cli is the command line. Each command calls one use case and prints the result
// as text, or as JSON for programs and agents.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/present"
)

// Service is what the commands need.
type Service interface {
	Follow(ctx context.Context, ticker, cik string) (app.Company, error)
	Companies(ctx context.Context) ([]app.Company, error)
	Refresh(ctx context.Context) ([]app.Refreshed, error)
	ImportPrices(ctx context.Context, ticker string, csv io.Reader) (int, error)
	Analyse(ctx context.Context, ticker string) (app.Analysis, error)
	Compare(ctx context.Context, tickers ...string) (app.Comparison, error)
	Evidence() app.Evidence
	Review(ctx context.Context) (app.Review, error)
	Kinds() []app.Kind
	CalculateAll(ctx context.Context, subject string, kinds ...string) (done []app.Calculation, failed []string)
	Calculations(ctx context.Context, subject string) ([]app.Calculation, error)
	AddNote(ctx context.Context, subject, text, source string) (bool, error)
	Notes(ctx context.Context, subject string) ([]app.Note, error)
	Opinions(ctx context.Context, ticker string) ([]app.Opinion, error)
}

// Opener returns the service. It is called only by commands that need it, so that asking
// for help neither needs nor creates a database.
type Opener func(context.Context) (Service, error)

// New returns the root command with every use case. Extra commands, which start the other
// front ends, are added beside them.
func New(open Opener, extra ...*cobra.Command) *cobra.Command {
	root := &cobra.Command{
		Use:           "market",
		Short:         "Long-term forecasts for listed companies, with their evidence",
		Long:          app.Notice + "\n\nForecasts how listed companies may do over one, three and five years, and shows how\nlittle or much evidence stands behind each model.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	c := commands{open: open}
	root.PersistentFlags().BoolVar(&c.json, "json", false, "print JSON")
	root.AddCommand(c.follow(), c.companies(), c.refresh(), c.importPrices(), c.analyse(), c.compare(), c.evidence(), c.review(), c.calculate(), c.notes(), c.opinions())
	root.AddCommand(extra...)
	return root
}

type commands struct {
	open Opener
	json bool
}

// action is a command's work, given the service.
type action func(cmd *cobra.Command, s Service, args []string) error

// run opens the service for an action. An interrupted command fails even if the action
// has something to show.
func (c *commands) run(do action) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		s, err := c.open(cmd.Context())
		if err != nil {
			return err
		}
		if err := do(cmd, s, args); err != nil {
			return err
		}
		return cmd.Context().Err()
	}
}

// print writes a result as text or JSON.
func (c *commands) print(cmd *cobra.Command, result any, text string) error {
	if !c.json {
		_, err := io.WriteString(cmd.OutOrStdout(), text)
		return err
	}
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(result)
}

func (c *commands) follow() *cobra.Command {
	var cik string
	cmd := &cobra.Command{
		Use:     "follow TICKER",
		Short:   "Follow a company",
		Example: "  market follow AAPL --cik 320193",
		Args:    cobra.ExactArgs(1),
		RunE: c.run(func(cmd *cobra.Command, s Service, args []string) error {
			company, err := s.Follow(cmd.Context(), args[0], cik)
			if err != nil {
				return err
			}
			return c.print(cmd, company, fmt.Sprintf("Following %s (%s).\n", company.Name, company.Ticker))
		}),
	}
	cmd.Flags().StringVar(&cik, "cik", "", "the number the SEC gave the company; may be left out if MARKETPRED_SEC_CONTACT is set")
	return cmd
}

func (c *commands) companies() *cobra.Command {
	return &cobra.Command{
		Use: "companies", Short: "List the companies followed", Args: cobra.NoArgs,
		RunE: c.run(func(cmd *cobra.Command, s Service, _ []string) error {
			all, err := s.Companies(cmd.Context())
			if err != nil {
				return err
			}
			return c.print(cmd, all, present.Companies(all))
		}),
	}
}

func (c *commands) refresh() *cobra.Command {
	return &cobra.Command{
		Use: "refresh", Short: "Download new research data, accounts and prices", Args: cobra.NoArgs,
		RunE: c.run(func(cmd *cobra.Command, s Service, _ []string) error {
			done, err := s.Refresh(cmd.Context())
			if printErr := c.print(cmd, done, present.Refreshed(done)); printErr != nil {
				return printErr
			}
			return err
		}),
	}
}

func (c *commands) importPrices() *cobra.Command {
	return &cobra.Command{
		Use:   "import-prices TICKER FILE",
		Short: "Read daily closing prices from a CSV file",
		Long:  "Read daily closing prices from a CSV file with the columns date and close.\nPrices should be adjusted for splits but not for dividends.",
		Args:  cobra.ExactArgs(2),
		RunE: c.run(func(cmd *cobra.Command, s Service, args []string) error {
			f, err := os.Open(args[1])
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }()
			n, err := s.ImportPrices(cmd.Context(), args[0], f)
			if err != nil {
				return err
			}
			return c.print(cmd, map[string]int{"changed": n}, fmt.Sprintf("%d prices are new or changed.\n", n))
		}),
	}
}

func (c *commands) analyse() *cobra.Command {
	return &cobra.Command{
		Use: "analyse TICKER", Aliases: []string{"analyze"}, Short: "Forecast a followed company", Args: cobra.ExactArgs(1),
		RunE: c.run(func(cmd *cobra.Command, s Service, args []string) error {
			a, err := s.Analyse(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return c.print(cmd, a, present.Analysis(a))
		}),
	}
}

func (c *commands) compare() *cobra.Command {
	return &cobra.Command{
		Use: "compare [TICKER...]", Short: "Set companies side by side; all that are followed if none is named",
		RunE: c.run(func(cmd *cobra.Command, s Service, args []string) error {
			all, err := s.Compare(cmd.Context(), args...)
			if err != nil {
				return err
			}
			if err := c.print(cmd, all, present.Comparison(all)); err != nil {
				return err
			}
			if len(all.Companies) == 0 && len(all.Failed) > 0 {
				return errors.New("no company could be analysed")
			}
			return nil
		}),
	}
}

func (c *commands) evidence() *cobra.Command {
	return &cobra.Command{
		Use: "evidence", Short: "Show how every model did in testing, failures included", Args: cobra.NoArgs,
		RunE: c.run(func(cmd *cobra.Command, s Service, _ []string) error {
			e := s.Evidence()
			return c.print(cmd, e, present.Evidence(e))
		}),
	}
}

func (c *commands) review() *cobra.Command {
	return &cobra.Command{
		Use: "review", Short: "Compare past forecasts with what happened", Args: cobra.NoArgs,
		RunE: c.run(func(cmd *cobra.Command, s Service, _ []string) error {
			r, err := s.Review(cmd.Context())
			if err != nil {
				return err
			}
			return c.print(cmd, r, present.Review(r))
		}),
	}
}
