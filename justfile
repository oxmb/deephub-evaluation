compose := "docker compose -p deephub --env-file .env -f upstream/deephub-basic-setup/docker-compose.yml -f compose.override.yaml"
api := "http://localhost:8081/deephub/v1"

# Start DeepHub, create the test hall and open the UI
default: up setup ui

up:
    {{compose}} up -d --wait

down:
    {{compose}} down

logs:
    {{compose}} logs -f deephub

ui:
    xdg-open http://localhost:8081

# Create zones, providers, trackables and the fence
setup labels="100":
    cd simulator && go run . -url {{api}} -labels {{labels}} setup

# Send positions and proximity updates until Ctrl-C
sim labels="100" rate="1":
    cd simulator && go run . -url {{api}} -labels {{labels}} -rate {{rate}} run

teardown labels="100":
    cd simulator && go run . -url {{api}} -labels {{labels}} teardown

test:
    cd simulator && go test ./...
