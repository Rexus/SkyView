"""Resolve a pull request's release intent and expected version."""

import argparse
from datetime import datetime, timedelta, timezone
import re


NUMBER = r"(0|[1-9][0-9]*)"
VERSION = re.compile(rf"v{NUMBER}\.{NUMBER}\.{NUMBER}(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?")
BETA = re.compile(rf"(?P<target>v[1-9][0-9]*\.{NUMBER}\.{NUMBER})-beta\.(?P<sequence>[1-9][0-9]*)")
PROMOTION = re.compile(rf"promote/(v[1-9][0-9]*\.{NUMBER}\.{NUMBER})")


def version_key(version):
    match = VERSION.fullmatch(version)
    if not match or len(version) > 120:
        raise ValueError(f"Invalid release version: {version!r}")
    major, minor, patch, pre = match.groups()
    identifiers = pre.split(".") if pre else []
    if any(part.isdigit() and len(part) > 1 and part[0] == "0" for part in identifiers):
        raise ValueError(f"Invalid numeric prerelease identifier in {version!r}")
    ordering = tuple((0, int(part)) if part.isdigit() else (1, part) for part in identifiers)
    return int(major), int(minor), int(patch), pre is None, ordering


def release_intent(branch, title):
    branch = branch.removeprefix("codex/")
    exact = branch.removeprefix("release/")
    if branch.startswith("release/promote/") and PROMOTION.fullmatch(exact):
        return exact
    if re.fullmatch(rf"v{NUMBER}\.{NUMBER}", exact):
        return exact + ".0"
    if VERSION.fullmatch(exact):
        version_key(exact)
        return exact
    if re.match(r"(feat|feature)[/-]", branch):
        return "minor"
    if re.match(r"(bug|fix|bugfix|hotfix)[/-]", branch):
        return "patch"
    if re.match(r"feat(?:\([^)]+\))?!?: ", title):
        return "minor"
    if re.match(r"fix(?:\([^)]+\))?!?: ", title):
        return "patch"
    return ""


def next_version(base, intent):
    major, minor, patch, _, _ = version_key(base)
    if not intent:
        return base
    beta = BETA.fullmatch(base)
    if promotion := PROMOTION.fullmatch(intent):
        target = promotion[1]
        if not beta or beta["target"] != target:
            raise ValueError(f"{base} is not an active beta for {target}")
    elif beta and intent in {"minor", "patch", beta["target"]}:
        target = f'{beta["target"]}-beta.{int(beta["sequence"]) + 1}'
    elif intent == "minor":
        target = f"v{major}.{minor + 1}.0"
        if major >= 1:
            target += "-beta.1"
    elif intent == "patch":
        target = f"v{major}.{minor}.{patch + 1}"
    else:
        target = intent
        target_major, target_minor, target_patch, stable, _ = version_key(target)
        if stable and target_major > major and target_minor == target_patch == 0:
            target += "-beta.1"
    if version_key(target) <= version_key(base):
        raise ValueError(f"Release version {target} must be newer than {base}")
    return target


def promotion_target(version):
    version_key(version)
    beta = BETA.fullmatch(version)
    return beta["target"] if beta else ""


def beta_ready(version, published, minor_hours, major_hours, now):
    target = promotion_target(version)
    if minor_hours <= 0 or major_hours <= 0:
        raise ValueError("The beta window must be a positive number of hours")
    if not target:
        return ""
    _, minor, patch, _, _ = version_key(target)
    hours = major_hours if minor == patch == 0 else minor_hours
    start = datetime.fromisoformat(published)
    if start.tzinfo is None:
        raise ValueError("The beta publication time must include a time zone")
    return target if now >= start + timedelta(hours=hours) else ""


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    intent = commands.add_parser("intent")
    intent.add_argument("branch")
    intent.add_argument("title")
    bump = commands.add_parser("next")
    bump.add_argument("base")
    bump.add_argument("intent")
    check = commands.add_parser("check")
    check.add_argument("version")
    promotion = commands.add_parser("promotion-target")
    promotion.add_argument("version")
    ready = commands.add_parser("beta-ready")
    ready.add_argument("version")
    ready.add_argument("published")
    ready.add_argument("minor_hours", type=int)
    ready.add_argument("major_hours", type=int)
    args = parser.parse_args()
    try:
        if args.command == "intent":
            print(release_intent(args.branch, args.title))
        elif args.command == "next":
            print(next_version(args.base, args.intent))
        elif args.command == "promotion-target":
            print(promotion_target(args.version))
        elif args.command == "beta-ready":
            print(beta_ready(args.version, args.published, args.minor_hours, args.major_hours,
                             datetime.now(timezone.utc)))
        else:
            version_key(args.version)
    except (ValueError, OverflowError) as error:
        parser.error(str(error))


if __name__ == "__main__":
    main()
