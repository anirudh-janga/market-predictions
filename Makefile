# Not Go's own default, ~/go/bin, because that is often missing from PATH.
BINDIR ?= $(HOME)/.local/bin

.PHONY: install
install:
	CGO_ENABLED=0 GOBIN="$(BINDIR)" go install ./cmd/market
	@echo "Installed $(BINDIR)/market"
	@case ":$$PATH:" in \
		*":$(BINDIR):"*) ;; \
		*) echo "Add $(BINDIR) to your PATH to run it as market." ;; \
	esac
