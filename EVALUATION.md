# Functional fit

Each check passes, fails or is open. Write the result and a short note. The
simulator gives the data: OX-Labels in a test hall, each attached to one
tracked asset with one position provider and one proximity provider.

| Check | Question | Result | Note |
|---|---|---|---|
| Zones and georeference | Does the UI show the test hall at the correct place, with OX-Labels in metres? | open | |
| Fences and events | Do entry and exit events of the material-call area arrive over WebSocket? | open | |
| Trackables | Does a tracked asset follow its OX-Label? | open | |
| Location rules | Can a rule choose between the position provider and the proximity provider of one asset? | open | |
| Proximity | Does DeepHub place an OX-Label near the Thread routers that see it? What does it do when two routers see it? | open | |
| Load | Do 100 OX-Labels at 1 Hz stay fluid in the UI? | open | |
