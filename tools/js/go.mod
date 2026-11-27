// Module vide : exclut tools/js (et son node_modules, dont certains paquets npm contiennent du Go)
// des « go test ./... », « go vet ./... » et golangci-lint du projet.
module github.com/puppetmaster/topos/tools/js

go 1.27.4
