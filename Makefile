CWD=$(shell pwd)

GOMOD=$(shell test -f "go.work" && echo "readonly" || echo "vendor")
LDFLAGS=-s -w

# https://github.com/tdewolff/minify/tree/master/cmd/minify
# go install github.com/tdewolff/minify/v2/cmd/minify@latest
MINIFY=$(shell which minify)

ALLOW_QUERY_EMBEDDINGS=false
FUZZTIME?=10s

TAGS=no_yzma

vulnup:
	go install golang.org/x/vuln/cmd/govulncheck@latest

vuln:
	govulncheck -show verbose ./...

fuzz:
	go test -mod $(GOMOD) -fuzz=FuzzPrepareQueryFTS5 -fuzztime=$(FUZZTIME) ./coarse
	go test -mod $(GOMOD) -fuzz=FuzzNormalizeAndTokenize -fuzztime=$(FUZZTIME) ./placeholder
	go test -mod $(GOMOD) -fuzz=FuzzStringBoundsToOrbBounds -fuzztime=$(FUZZTIME) .
	go test -mod $(GOMOD) -fuzz=FuzzParseLangTag -fuzztime=$(FUZZTIME) ./whosonfirst

cli:
	go build -tags $(TAGS) -mod $(GOMOD) -ldflags="$(LDFLAGS)" -o bin/wof-coarse-geocoder-index cmd/wof-coarse-geocoder-index/main.go
	go build -tags $(TAGS) -mod $(GOMOD) -ldflags="$(LDFLAGS)" -o bin/wof-coarse-geocoder-index-tgn cmd/wof-coarse-geocoder-index-tgn/main.go
	go build -tags $(TAGS) -mod $(GOMOD) -ldflags="$(LDFLAGS)" -o bin/wof-coarse-geocoder-query cmd/wof-coarse-geocoder-query/main.go
	go build -tags $(TAGS) -mod $(GOMOD) -ldflags="$(LDFLAGS)" -o bin/wof-coarse-geocoder-query-fs cmd/wof-coarse-geocoder-query-fs/main.go
	go build -tags $(TAGS) -mod $(GOMOD) -ldflags="$(LDFLAGS)" -o bin/wof-coarse-geocoder-server cmd/wof-coarse-geocoder-server/main.go

wasmjs:
	GOOS=js GOARCH=wasm \
		go build -mod $(GOMOD) -ldflags="$(LDFLAGS)" -tags "$(TAGS),wasmjs" \
		-o work/geocoder-query.wasm \
		cmd/wof-coarse-geocoder-query-wasm/main.go

dist-all:
	@make dist-js
	@make dist-css
	cp dist/sfomuseum.geocoder.bundle.min.js http/www/demo/javascript/sfomuseum.geocoder.bundle.min.js
	cp dist/sfomuseum.geocoder.bundle.min.css http/www/demo/css/sfomuseum.geocoder.bundle.min.css

dist-js:
	$(MINIFY) -b -o dist/sfomuseum.geocoder.bundle.min.js \
		javascript/sfomuseum.geocoder.js \
		javascript/sfomuseum.geocoder.georeference.js \
		javascript/sfomuseum.geocoder.geotag.js \
		javascript/sfomuseum.geocoder.geotag.leaflet.control.js

dist-css:
	$(MINIFY) -b -o dist/sfomuseum.geocoder.bundle.min.css \
		javascript/sfomuseum.geocoder.dialog.css \
		javascript/sfomuseum.geocoder.georeference.css

lambda:
	@make lambda-server-fs

# Remember: This is building wof-coarse-geocoder-server-fs and not wof-coarse-geocoder-server.
# The former will bundle any .db files placed in the x/fs folder with the Lambda function.
# Also remember that these .db files are explicitly disallowed from version control.

lambda-server-fs:
	if test -f bootstrap; then rm -f bootstrap; fi
	if test -f geocoder-server.zip; then rm -f geocoder-server.zip; fi
	GOARCH=arm64 GOOS=linux go build -mod $(GOMOD) -ldflags="$(LDFLAGS)" -tags "$(TAGS),lambda.norpc" -o bootstrap cmd/wof-coarse-geocoder-server-fs/main.go
	zip geocoder-server.zip bootstrap
	rm -f bootstrap

server:
	go run -tags $(TAGS) -mod $(GOMOD) cmd/wof-coarse-geocoder-server/main.go \
		-demo \
		-verbose \
		-allow-query-embeddings=$(ALLOW_QUERY_EMBEDDINGS) \
		-server-uri http://localhost:8080 \
		-geocoder-uri $(GEOCODER_URI)

fixtures-coarse:
	go run cmd/wof-coarse-geocoder-wof-record/main.go ./fixtures/ca.geojson > ./fixtures/ca-coarse.json
	go run cmd/wof-coarse-geocoder-wof-record/main.go ./fixtures/ny.geojson > ./fixtures/ny-coarse.json
	go run cmd/wof-coarse-geocoder-wof-record/main.go ./fixtures/nyc.geojson > ./fixtures/nyc-coarse.json
	go run cmd/wof-coarse-geocoder-wof-record/main.go ./fixtures/sf.geojson > ./fixtures/sf-coarse.json
	go run cmd/wof-coarse-geocoder-wof-record/main.go ./fixtures/sfo.geojson > ./fixtures/sfo-coarse.json
	go run cmd/wof-coarse-geocoder-wof-record/main.go ./fixtures/t3.geojson > ./fixtures/t3-coarse.json
	go run cmd/wof-coarse-geocoder-wof-record/main.go ./fixtures/us.geojson > ./fixtures/us-coarse.json

bump-http:
	find . -name '*.go' | xargs perl -i -p -e 's/github.com\/aaronland\/go-http\/$(OLD)/github.com\/aaronland\/go-http\/$(NEW)/g'

bump-wof:
	find . -name '*.go' | xargs perl -i -p -e 's/github.com\/whosonfirst\/go-whosonfirst\/$(OLD)/github.com\/whosonfirst\/go-whosonfirst\/$(NEW)/g'
