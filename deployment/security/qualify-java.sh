#!/usr/bin/env bash
set -euo pipefail

if [[ ${1:-} == --compile ]]; then
  mapfile -d '' -t sources < "$SKYVIEW_CODEQL_SOURCES"
  javac --release 21 -encoding UTF-8 -classpath "$SKYVIEW_CODEQL_JAR" \
    -d "$SKYVIEW_CODEQL_CLASSES" "${sources[@]}"
  exit
fi

if [[ $# != 3 ]]; then
  printf 'Usage: %s CODEQL_EXECUTABLE PILOT_DIRECTORY REPORT_DIRECTORY\n' "$0" >&2
  exit 2
fi
codeql=$(realpath -e -- "$1")
pilot=$(realpath -e -- "$2")
kernel=$(realpath -e -- "$pilot/kernel.jar")
mkdir -p -- "$3"
output=$(realpath -e -- "$3")
cd "$(dirname "$0")/../.."

export LC_ALL=C
umask 077
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

identity=$(go run ./cmd/skyview standards-info -toolchain "$pilot")
kernel_sha=$(jq -er '.runtimeSHA256 | select(test("^[0-9a-f]{64}$"))' <<< "$identity")
printf '%s  %s\n' "$kernel_sha" "$kernel" | sha256sum --check
git ls-files -z -- '*.java' > "$work/sources"
mapfile -d '' -t sources < "$work/sources"
if (( ${#sources[@]} == 0 )); then
  printf 'No tracked Java sources to qualify.\n' >&2
  exit 1
fi
jq -cn '$ARGS.positional' --args "${sources[@]}" > "$work/expected.json"

export SKYVIEW_CODEQL_SOURCES="$work/sources"
export SKYVIEW_CODEQL_JAR="$kernel"
export SKYVIEW_CODEQL_CLASSES="$work/classes"
mkdir "$SKYVIEW_CODEQL_CLASSES" "$work/source"
cp --parents -- deployment/security/qualify-java.sh "${sources[@]}" "$work/source"
"$codeql" database create "$work/database" --source-root "$work/source" --language java \
  --threads 2 --ram 4096 --command 'bash deployment/security/qualify-java.sh --compile'
"$codeql" query run --database "$work/database" --threads 2 --ram 4096 \
  --output "$work/coverage.bqrs" deployment/security/java-coverage/JavaCoverage.ql
"$codeql" bqrs decode --format=json "$work/coverage.bqrs" > "$work/coverage.json"
"$codeql" database analyze "$work/database" 'codeql/java-queries:codeql-suites/java-code-scanning.qls' \
  --threads 2 --ram 4096 --format=sarifv2.1.0 --sarif-include-diagnostics \
  --output "$output/java.sarif"

jq -en --slurpfile expected "$work/expected.json" --slurpfile coverage "$work/coverage.json" \
  --slurpfile sarif "$output/java.sarif" --arg revision "$(git rev-parse HEAD)" \
  --arg kernelSHA256 "$kernel_sha" --arg codeqlVersion "$("$codeql" version --format=terse)" \
  --arg javacVersion "$(javac -version 2>&1)" '
  def percentage($resolved; $total): if $total > 0 then ($resolved * 100 / $total | floor) else null end;
  ($coverage[0]["#select"].tuples | map({
    path: .[0], calls: .[1], resolvedCalls: .[2], expressions: .[3], knownTypes: .[4]
  }) | map(select(.path as $path | $expected[0] | index($path))) | sort_by(.path)) as $files |
  ($expected[0] | sort) as $paths |
  ($sarif[0].runs | select(length > 0) |
    map(select((.invocations | length) > 0 and all(.invocations[]; .executionSuccessful)))) as $runs |
  if ($files | map(.path)) != $paths then error("CodeQL did not extract every tracked Java source")
  elif ($runs | length) != ($sarif[0].runs | length) then error("CodeQL analysis did not complete successfully")
  else
    (percentage(($files | map(.resolvedCalls) | add); ($files | map(.calls) | add))) as $callCoverage |
    (percentage(($files | map(.knownTypes) | add); ($files | map(.expressions) | add))) as $typeCoverage |
    ([$runs[] |
      ([.tool.driver.rules[]?, .tool.extensions[]?.rules[]?] |
        map(select(.properties["security-severity"] != null) |
          {key: .id, value: (.properties["security-severity"] | tonumber)}) | from_entries) as $severity |
      .results[]? | select((.baselineState // "") != "absent") | $severity[.ruleId] // 0
    ]) as $findings |
    {
      revision: $revision, kernelSHA256: $kernelSHA256, codeqlVersion: $codeqlVersion, javacVersion: $javacVersion,
      minimumCoveragePercent: 85, callCoveragePercent: $callCoverage, typeCoveragePercent: $typeCoverage,
      files: $files, findings: ($findings | length), highOrCritical: ($findings | map(select(. >= 7)) | length)
    } | .passed = (.callCoveragePercent >= .minimumCoveragePercent and
      .typeCoveragePercent >= .minimumCoveragePercent and .highOrCritical == 0)
  end
' > "$work/qualification.json"
mv -- "$work/qualification.json" "$output/qualification.json"
jq -e .passed "$output/qualification.json" > /dev/null
