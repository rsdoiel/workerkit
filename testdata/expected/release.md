# Go modules to release

Release the stages in order. Modules within a stage do not depend on each
other. Before releasing a module, require the new versions of the modules
it comes after.

## Stage 1

1. **fountain** (`fountain`), last release v1.0.0
    - `example.com/x` added v1.0.0
2. **know** (`know`), last release v0.0.1
    - `example.com/y` added v1.0.0

## Stage 2

3. **fdx** (`fdx`), last release v1.0.0
    - after: fountain
    - `github.com/me/fountain` v0.9.0 → v1.0.0
4. **know/sem** (`know/sem`), last release sem/v0.0.1
    - after: know
    - requirements unchanged; listed for the releases above
5. **osf** (`osf`), last release v1.0.0
    - after: fountain
    - `github.com/me/fountain` v0.9.0 → v1.0.0

## Stage 3

6. **aaa** (`aaa`), last release v0.0.1
    - after: fdx, fountain, osf
    - requirements unchanged; listed for the releases above

## Never released

Not ordered, but they require a module listed above.

- **fresh** (`fresh`): fountain
