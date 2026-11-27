BINARY := bin/cursor-recolor
GOFLAGS := -ldflags="-s -w"
TEMPLATE := cmd/cursor-recolor/assets/template.tar.gz

.PHONY: all build test template clean

all: build

build:
	go build $(GOFLAGS) -o $(BINARY) ./cmd/cursor-recolor

test:
	go test -v ./...

# Rebuild the two-ink template from a coloured source theme, e.g. the build
# that shipped before the template was made two-ink:
#   git show ec65742:cmd/cursor-recolor/assets/template.tar.gz > /tmp/colour-theme.tar.gz
#   make template TEMPLATE_SOURCE=/tmp/colour-theme.tar.gz
template:
	@test -n "$(TEMPLATE_SOURCE)" || { echo "usage: make template TEMPLATE_SOURCE=colour-theme.tar.gz"; exit 2; }
	go run ./cmd/make-template -in $(TEMPLATE_SOURCE) -out $(TEMPLATE)

clean:
	rm -rf bin/
