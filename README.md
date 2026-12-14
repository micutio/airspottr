[<img src="./assets/icon.png" width="100" />](./assets/icon.png)

# airspottr — Plane Spotting In Your Terminal

A command line tool, which shows real-life aircraft in your surrounding
and keeps track of rare aircraft types, airlines and countries of origin.

## Output

- list of aircraft now in the vicinity of a given geographical coordinate
- the fastest aircraft overall recorded
- the highest aircraft overall recorded
- list of aircraft types by rarity
- list of airlines/operators by rarity
- list of countries of origin by rarity

## TODO

- [ ] recording of rare orgin/destination airports
- [ ] allow tracking individual aircraft
- [ ] option to clear history
- [ ] consider order of magnitude surprisal score (`log10(total/count)`)
- [ ] consider individual rarity metrics for type, operator, country, airport
- [ ] consider several tiers of rarity (e.g.: common, rare, epic, legendary)
- [ ] express change of rarity over time
- [x] !High Priority! **separate history per location**
- [x] show total uptime in summaries
- [x] show location in TUI and maybe ticker output
- [x] TUI checkboxes to toggle notifications for type/operator/country individually
- [x] colored console output
- [x] graceful shutdown
- [x] current aircraft closest to your location
- [x] more flight information, e.g.: origin, destination, flight time remaining
- [x] more unit testing

## Reference Data Updates

The embedded CSV datasets in `data/` are kept up to date via a monthly GitHub Actions workflow (`.github/workflows/update-data.yml`, also triggerable manually via `workflow_dispatch`) that opens a pull request after validating the updated files against `go test -race ./...`.

To refresh the datasets locally on demand:

```sh
go run ./cmd/updatedata
# or
go generate ./data
```

### Data Sources & Attribution

- Aircraft type designators (`data/ICAOList.csv`) and airline 3-letter operator codes (`data/Airlines.csv`) are sourced from [Mictronics/aircraft-database](https://github.com/Mictronics/aircraft-database), made available under the [Open Data Commons Attribution License (ODC-By)](https://opendatacommons.org/licenses/by/1-0/).
- Military operator codes (`data/MilICAOOperatorLookUp.csv`), ICAO 24-bit hex ranges (`data/ICAOHexRange.csv`), and registration prefixes (`data/RegPrefixList.csv`) are sourced from [rikgale/ICAOList](https://github.com/rikgale/ICAOList).

## Links for further investigation

### Flight Tracking APIs

Free ADSB APIs:

- https://opendata.adsb.fi/api/v2/ (https://github.com/adsbfi/opendata)
- https://github.com/ADSB-One/api
- https://airplanes.live/api-guide/
  - might shift to feeder only
- https://api.adsb.lol/docs
- https://openskynetwork.github.io/opensky-api/rest.html
  - limited to [now] time, but access to bounding boxes and airport ARR/DEP
- example for antarctica bounding box: https://opensky-network.org/api/states/all?lamin=-90&lomin=-180&lamax=-50&lomax=180

### Airline code to name mappings

- https://github.com/tbouron/MMM-FlightTracker

### Various ICAO code mappings

- https://github.com/rikgale/ICAOList

### Raw ADS-B data parsing in Go

- https://github.com/cjkreklow/go-adsb
