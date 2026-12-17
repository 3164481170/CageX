"""Check the local resolver path without sending queries to a public server."""
from pathlib import Path
import socket
import sys

servers = [line.split()[1:] for line in Path("/etc/resolv.conf").read_text().splitlines()
           if line.split()[:1] == ["nameserver"]]
if servers != [["127.0.0.1"]]:
    sys.exit("Unexpected desktop resolver")
for family, expected in [(socket.AF_INET, "192.0.2.42"), (socket.AF_INET6, "2001:db8::42")]:
    addresses = socket.getaddrinfo("cagex-check.invalid.", None, family, socket.SOCK_STREAM)
    if {row[4][0] for row in addresses} != {expected}:
        sys.exit("Unexpected gateway response")
