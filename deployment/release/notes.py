"""Build GitHub release notes from the changes that reached the signed release."""

import argparse
import json
import re
import subprocess

from version import VERSION, version_key


SECTIONS = ("Added", "Fixed", "Improved", "Other changes")
ISSUE = re.compile(r"(?<![\w/])#([1-9]\d*)\b(?!\])")
CONVENTIONAL_TITLE = re.compile(r"^(\w+)(?:\([^)]+\))?!?:\s+(.+)$")
CLOSING_ISSUE = re.compile(r"\b(?:fix(?:es|ed)?|clos(?:e|es|ed)|resolv(?:e|es|ed))\s+#([1-9]\d*)\b", re.I)


def command(*args):
    return subprocess.check_output(args, encoding="utf-8").strip()


def api_pages(endpoint):
    return [item for page in json.loads(command("gh", "api", "--paginate", "--slurp", endpoint)) for item in page]


def previous_stable(tag, reachable_tags, releases):
    published = {release["tag_name"] for release in releases if not release["draft"] and not release["prerelease"]}
    target = version_key(tag)
    candidates = [version for version in reachable_tags if version in published and "-" not in version
                  and VERSION.fullmatch(version) and version_key(version) < target]
    return max(candidates, key=version_key, default="")


def section_bullets(body, headings):
    reading = False
    bullets = []
    for line in body.splitlines():
        if line.startswith("#"):
            reading = line.lstrip("#").strip().casefold() in headings
        if reading and line.startswith(("- ", "* ")) and line[2:].strip():
            bullets.append(line[2:].strip())
    return bullets


def entries(title, body):
    body = re.sub(r"<!--.*?-->", "", body.replace("\r\n", "\n"), flags=re.S)
    notes = [(bullet.split(" ", 1)[0], bullet) for bullet in section_bullets(body, {"release notes"})
             if " " in bullet and bullet.split(" ", 1)[0] in SECTIONS[:3]]
    if notes:
        return notes

    match = CONVENTIONAL_TITLE.fullmatch(title)
    kind, detail = match.groups() if match else ("", title)
    heading = {"feat": "Added", "fix": "Fixed", "perf": "Improved"}.get(kind, "Other changes")
    closing = list(dict.fromkeys(CLOSING_ISSUE.findall(body)))
    changes = section_bullets(body, {"change", "changes", "summary"})
    if changes:
        # Older PRs often described several changes in this section.
        verbs = {"add": "Added", "added": "Added", "fix": "Fixed", "fixed": "Fixed",
                 "improve": "Improved", "improved": "Improved"}
        mentioned = {issue for change in changes for issue in ISSUE.findall(change)}
        for change in changes:
            label = verbs.get(change.split(" ", 1)[0].casefold(), heading)
            notes.append((label, change))
        notes.extend(("Fixed", f"Fixed #{issue}") for issue in closing if issue not in mentioned)
        return notes
    if heading == "Fixed" and closing:
        return [(heading, "Fixed " + ", ".join(f"#{issue}" for issue in closing))]
    if heading != "Other changes":
        verb = {"Added": "add", "Fixed": "fix", "Improved": "improve"}[heading]
        detail = re.sub(rf"^(?:{verb}|{heading})\s+", "", detail, flags=re.I)
        detail = f"{heading} {detail}"
    return [(heading, detail)]


def release_notes(repository, tag, base, changes):
    url = f"https://github.com/{repository}"
    sections = {heading: [] for heading in SECTIONS}
    for revision, subject, pull in changes:
        if pull and re.fullmatch(r"release/promote/v\d+\.\d+\.\d+", pull["head"]["ref"]):
            continue
        if pull:
            title = pull["title"]
            detail_link = f"[PR #{pull['number']}]({url}/pull/{pull['number']})"
        else:
            title = subject
            detail_link = f"[`{revision[:12]}`]({url}/commit/{revision})"
        for heading, detail in entries(title, (pull or {}).get("body") or ""):
            detail = ISSUE.sub(lambda match: f"[#{match[1]}]({url}/issues/{match[1]})", detail)
            sections[heading].append(f"- {detail} ({detail_link})")
    lines = []
    for heading, items in sections.items():
        if items:
            lines.extend([f"## {heading}", "", *items, ""])
    if base:
        lines.append(f"[Full changelog]({url}/compare/{base}...{tag})")
    return "\n".join(lines)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("repository")
    parser.add_argument("tag")
    args = parser.parse_args()
    tag_ref = f"refs/tags/{args.tag}"
    base = previous_stable(args.tag, command("git", "tag", "--merged", tag_ref).splitlines(),
                           api_pages(f"repos/{args.repository}/releases?per_page=100"))
    revisions = f"refs/tags/{base}..{tag_ref}" if base else tag_ref
    log = command("git", "log", "--first-parent", "--reverse", "--format=%H%x09%s", revisions)
    changes = []
    for row in log.splitlines():
        revision, _, subject = row.partition("\t")
        pulls = api_pages(f"repos/{args.repository}/commits/{revision}/pulls?per_page=100")
        pull = next((pr for pr in pulls if pr["merge_commit_sha"] == revision and pr["base"]["ref"] == "main"
                     and pr["base"]["repo"]["full_name"] == args.repository), None)
        changes.append((revision, subject, pull))
    print(release_notes(args.repository, args.tag, base, changes))


if __name__ == "__main__":
    main()
