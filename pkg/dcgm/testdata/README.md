# DCGM test data

## Native fixtures

`dcgm_native_unit_test` links C fixtures into the Go test binary. The fixtures
use the checked-in DCGM headers. They check native requests, supply responses,
and record calls when needed. The Go tests call the bindings and assert their
results. The target needs neither a GPU nor an installed DCGM library.

To add a native test:

1. Add the C code to the existing feature fixture, or create
   `<feature>_native_fixture.c`. Give each DCGM symbol one owner. Put controls
   used across source files in a private fixture header.
2. Add the Go case next to the feature's native tests. Tag new Go files with
   `linux && cgo && dcgm_native_fixture`. Use
   `setupLinkedNativeFixture` if the binding needs a loaded library. Pass the
   feature's handle and the session count expected by the binding. Reset
   mutable fixture state before the case and register its reset with
   `t.Cleanup`. Keep these tests serial because they share process state.
3. Use expected values defined in the Go test. Give invalid native requests
   a distinct result from errors the test intentionally injects. Record call
   order when it proves behavior such as session rollback.
4. Register new sources and headers in `dcgm_native_unit_test` in
   [BUILD.bazel](../BUILD.bazel). Add new Go files to the Gazelle exclusions
   there. Run the target with:

   ```sh
   bazel test --config=ci //pkg/dcgm:dcgm_native_unit_test
   ```

See [config_native_test.go](../config_native_test.go) and
[config_health_native_fixture.c](config_health_native_fixture.c) for a feature
fixture. Session tests that call the real loader handle its lifetime explicitly.
The tests for library search and missing symbols build `error_handling.c` as a
shared library and use a subprocess to give the loader a fresh environment.

## Public API inventory

`public_api.csv` classifies every function declared with `DCGM_PUBLIC_API` in
`dcgm_agent.h`. `TestPublicAPIInventory` checks declarations against the table
in both directions and verifies native calls for entries marked `bound`.

The inventory deliberately excludes `dcgm_test_apis.h` as a whole. DCGM labels
that header's APIs for testing, debugging, and private modules as "not officially
supported". Its use of `DCGM_PUBLIC_API` marks symbol visibility rather than a
support guarantee. Existing bindings for selected functions from that header do
not imply complete coverage of its declarations. Declarations also present in
`dcgm_agent.h` remain covered there.

A `not bound yet` entry records a public function whose Go binding is not
implemented. It requires a reason; native-call evidence is checked only for
`bound` entries.

An `excluded` function stays in the table with a reason, including deliberate
binding-scope choices such as manual policy-loop control. An exclusion does not
imply that DCGM deprecated the function unless its header says so.
