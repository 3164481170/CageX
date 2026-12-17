"""Resolve the desktop time zone before starting X, D-Bus and GUI applications."""
import re
import subprocess
import sys
from zoneinfo import ZoneInfo, ZoneInfoNotFoundError


def resolve(mode):
    zone = mode
    if mode == "auto":
        # Run inside the workbench, sharing its gateway. Do not follow redirects,
        # use user curl settings, or send any credentials to the lookup service.
        zone = subprocess.check_output([
            "curl", "-q", "--noproxy", "*", "-fs", "--max-filesize", "128",
            "--max-time", "6", "https://ipinfo.io/timezone",
        ], timeout=8).decode("ascii").strip()
    if not re.fullmatch(r"(?:UTC|[A-Za-z]+(?:/[A-Za-z0-9_+-]+){1,2})", zone) or len(zone) > 80:
        raise ValueError("Invalid time zone")
    ZoneInfo(zone)
    return zone


if __name__ == "__main__":
    try:
        print(resolve(sys.argv[1]))
    except (OSError, ValueError, ZoneInfoNotFoundError, subprocess.SubprocessError):
        sys.exit(1)
