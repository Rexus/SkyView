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
mkdir -p -- "$3"
output=$(realpath -e -- "$3")
category=${SKYVIEW_CODEQL_SARIF_CATEGORY:-}
sarif_options=(--sarif-include-diagnostics)
if [[ -n "$category" ]]; then
  rm -f -- "$output/java-publish.sarif"
  sarif_options+=(--sarif-add-baseline-file-info "--sarif-category=$category")
fi
codeql=$(realpath -e -- "$1")
pilot=$(realpath -e -- "$2")
kernel=$(realpath -e -- "$pilot/kernel.jar")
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
  --threads 2 --ram 4096 --format=sarifv2.1.0 "${sarif_options[@]}" \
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
  ($sarif[0].runs) as $runs |
  if ($files | map(.path)) != $paths then error("CodeQL did not extract every tracked Java source")
  elif ($sarif | length) != 1 or $sarif[0].version != "2.1.0" or
    ($runs | type != "array" or length == 0) or
    any($runs[]; .tool.driver.name != "CodeQL" or (.results | type != "array") or
      (.invocations | type != "array" or length == 0 or any(.[]; .executionSuccessful != true)))
  then error("CodeQL analysis did not complete successfully")
  else
    (percentage(($files | map(.resolvedCalls) | add); ($files | map(.calls) | add))) as $callCoverage |
    (percentage(($files | map(.knownTypes) | add); ($files | map(.expressions) | add))) as $typeCoverage |
    ([$runs[] |
      ([.tool.driver.rules[]?, .tool.extensions[]?.rules[]?] |
        map({key: .id, value: ((.properties["security-severity"] // 0) | tonumber)}) |
        group_by(.key) | map(max_by(.value)) | from_entries) as $severity |
      .results[] | select((.baselineState // "") != "absent") |
        .ruleId as $rule |
        if ($rule | type != "string" or length == 0) or ($severity | has($rule) | not)
        then error("CodeQL finding has no rule metadata") else $severity[$rule] end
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
if [[ -n "$category" ]] && jq -e '
  .callCoveragePercent >= .minimumCoveragePercent and .typeCoveragePercent >= .minimumCoveragePercent
' "$output/qualification.json" > /dev/null; then
  python3 -B deployment/security/prepare-java-sarif.py "$output/java.sarif" "$work/expected.json" "$category" \
    > "$work/java-publish.sarif"
  mv -- "$work/java-publish.sarif" "$output/java-publish.sarif"
fi
jq -e .passed "$output/qualification.json" > /dev/null
