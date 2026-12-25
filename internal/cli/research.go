package cli

import (
	"errors"
	"strings"

	"github.com/spf13/cobra"

	"github.com/anirudh-janga/market-predictions/internal/present"
)

func (c *commands) calculate() *cobra.Command {
	return &cobra.Command{
		Use:     "calculate SUBJECT [KIND...]",
		Short:   "Run statistics, volatility, chaos measures and simulations",
		Long:    "Run calculations on the stored returns of a followed company, or of us-market.\nThe kinds are returns, volatility, chaos and simulation; all run if none is named.\nThe first run needs uv or MARKETPRED_PYTHON. No forecast uses the results.",
		Example: "  market calculate us-market\n  market calculate AAPL simulation",
		Args:    cobra.MinimumNArgs(1),
		RunE: c.run(func(cmd *cobra.Command, s Service, args []string) error {
			done, failed := s.CalculateAll(cmd.Context(), args[0], args[1:]...)
			if len(done) == 0 {
				return errors.New(strings.Join(failed, "\n"))
			}
			return c.print(cmd, map[string]any{"results": done, "failed": failed}, present.Calculations(done, failed))
		}),
	}
}

func (c *commands) notes() *cobra.Command {
	return &cobra.Command{
		Use: "notes SUBJECT", Short: "List what agents noted about a company, or about us-market", Args: cobra.ExactArgs(1),
		RunE: c.run(func(cmd *cobra.Command, s Service, args []string) error {
			all, err := s.Notes(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return c.print(cmd, all, present.Notes(all))
		}),
	}
}

func (c *commands) opinions() *cobra.Command {
	return &cobra.Command{
		Use: "opinions TICKER", Short: "List what agents concluded about a company", Args: cobra.ExactArgs(1),
		RunE: c.run(func(cmd *cobra.Command, s Service, args []string) error {
			all, err := s.Opinions(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return c.print(cmd, all, present.Opinions(all))
		}),
	}
}
