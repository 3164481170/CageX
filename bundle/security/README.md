# Desktop seccomp policy

The unmodified base file `moby-default.json` is from [moby/profiles](https://github.com/moby/profiles/blob/8c7b0d245fcc96dcb12ded02e1c2a976933cda90/seccomp/default.json), commit 8c7b0d245fcc96dcb12ded02e1c2a976933cda90, under Apache-2.0 (see LICENSE). SHA-256 is 3320527d4568265ac97a077609b1bfd4cfd0d789eeb9239b7e094b1526675406.

CageX adds four exact-argument allow rules in security.go and writes the result to security/desktop.json in the instance directory. This profile applies to the Linux amd64/arm64 workbench only. It replaces the engine's built-in seccomp profile for that container. The network gateway uses its original settings.

The additions permit Chromium to test for unprivileged user namespaces, isolate its zygote in user, PID and network namespaces, create a nested user namespace, and isolate each renderer in a PID namespace. They apply to all processes in the workbench. The profile does not grant general namespace creation or change clone3, setns, mount or ptrace. No new capabilities are added. The workbench additionally sets no-new-privileges. User namespaces expose extra kernel code, so keep Docker and the host kernel up to date. Do not use this profile to override a mandatory organization policy.

Review changes to the upstream default on Docker upgrades. If the host blocks unprivileged user namespaces outside seccomp, the additional rules cannot override that restriction.
