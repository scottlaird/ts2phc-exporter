# Build and package ts2phc-exporter.
#
#   make            build ./ts2phc-exporter for this machine
#   make test       go vet + go test -race
#   make deb        dist/ts2phc-exporter_<version>_{amd64,arm64}.deb (needs nfpm:
#                   go install github.com/goreleaser/nfpm/v2/cmd/nfpm@latest)
#   make deb-arm64  one architecture: amd64 or arm64 (Raspberry Pi)
#
# VERSION: on a tagged commit, the tag (v1.2.3 -> 1.2.3). Past a tag,
# 1.2.3+git<date>.<sha>, which Debian sorts after 1.2.3 and before 1.2.4.
# With no tag at all, 0.0.0~git<date>.<sha>, before any real release.

EXACT   := $(shell git describe --tags --exact-match 2>/dev/null)
TAG     := $(shell git describe --tags --abbrev=0 2>/dev/null)
SHA     := $(shell git rev-parse --short HEAD 2>/dev/null)
SNAP    := git$(shell date -u +%Y%m%d).$(SHA)
ifneq ($(EXACT),)
VERSION ?= $(patsubst v%,%,$(EXACT))
else ifneq ($(TAG),)
VERSION ?= $(patsubst v%,%,$(TAG))+$(SNAP)
else
VERSION ?= 0.0.0~$(SNAP)
endif

ARCHES := amd64 arm64   # the same names in Debian, Go and nfpm

.PHONY: all build test deb clean FORCE
.SECONDARY:   # keep the cross-built binaries the pattern rule makes

all: build

build:
	go build .

test:
	go vet ./...
	go test -race ./...

# FORCE makes the binaries rebuild every time, so that a stale one in dist/ is
# never packaged. go build is incremental, so this costs little.
dist/ts2phc-exporter-linux-%: FORCE
	mkdir -p dist
	GOOS=linux GOARCH=$* CGO_ENABLED=0 go build -trimpath -o $@ .

FORCE:

deb-%: dist/ts2phc-exporter-linux-%
	cp $< dist/ts2phc-exporter-bin
	VERSION='$(VERSION)' ARCH='$*' nfpm package --config nfpm.yaml --packager deb --target dist/
	rm -f dist/ts2phc-exporter-bin

deb: $(addprefix deb-,$(ARCHES))
	@ls -1 dist/*.deb

clean:
	rm -rf dist ts2phc-exporter
