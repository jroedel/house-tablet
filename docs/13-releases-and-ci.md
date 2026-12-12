# 13 — Releases and CI

Status: agreed (Jeff, 5 Dec 2026).

Follows Scanner's doc 09 and reconcile-checks' doc 10, "Push
to deploy", "How the release is built", "Checks on every pull request" and
"The release signing key", brought over as they are unless written otherwise
here.

## Push to deploy (Jeff, 5 Dec 2026)

Claude Code opens a pull request; **the engineer's only act is to merge
it**; minutes later the tablet on the wall has it.

| Step | Time | Note |
|---|---|---|
| PR opened → checks pass | 5–10 min | before the review, so not on the clock; the emulator is the slow part |
| A person reviews and merges | | the one human step |
| Merge → release published | 5–10 min | a Go build and a Gradle build, then the gates; reconcile-checks' Go-only release takes 4–5 min |
| Release → the tablet finds it | up to 5 min | doc 12 |
| Download, check, install, restart | about 1 min | |

So **about 10–15 minutes**, against Scanner's 10. To measure once it runs,
and to cut if the emulator gate makes it slow (it can move to the PR's
checks only).

## The path

1. **A pull request**; `main` protected: a PR is the only way in, no force
   push, conversations resolved.
2. **CI** (`ci.yml`): for the Go core, lint, race tests, `govulncheck`; the
   `gomobile bind` and Gradle build; Android lint; the **update test in an
   emulator** (below). Side by side, cached, docs-only PRs skipped, a stale
   run cancelled.
3. **A person merges.** The PR says what changes on the wall; a PR touching
   the shell says so in its title (CLAUDE.md, section 0).
4. **The release workflow** (`release.yml`) on the push to `main`:
   - the `ready` gate: nothing is released until `release-cert.sha256` is on
     `main`;
   - the next version from the last release and the PR's `release: minor` /
     `release: major` label (`scripts/releaseversion`), and the **versionCode
     derived from it** (X·10000 + Y·100 + Z), always rising;
   - the checks again; build; sign the APK with the release key;
     `SHA256SUMS`;
   - the gates: `apksigner verify` passes and the certificate's SHA-256
     equals the committed `release-cert.sha256`; the versionCode is above the
     last release's; **the previous release updates to this one** in the
     emulator; the draft carries every file;
   - publish. Queued, never cancelled; a failed gate leaves a draft and
     nothing reaches the tablet.
5. **The tablet** finds it within five minutes (doc 12).

Undoing is forward: a revert PR becomes the next version. Pausing: a person
disables the release workflow on GitHub.

## The update test, in an emulator

The Android twin of Scanner's self-update test, and the most important gate,
because a broken updater can't be fixed by a release (doc 12). In CI, on an
x86_64 emulator, freshly made:

1. Install the **previous release's** APK, as downloaded, and make it Device
   Owner.
2. Point it at a fake release server serving this release.
3. Check it finds, checks and installs the new APK **with no tap**, and the
   new version starts and answers its health check.
4. And that it **refuses**: an APK signed by another key, a wrong hash, a
   lower versionCode, a draft.

The emulator runs the **same Android version as the tablet** (doc 03), as a
Google APIs image with no account on it, so Device Owner can be set the
same way as on the wall (doc 04).

**The first release** has no release before it, so its gate installs it
fresh, makes it Device Owner and checks it starts and is healthy; the
update itself is first tested by the second release. The tablet is not
provisioned until there are two (doc 04, step 8).

**Pointing it at the fake server.** The update address is configuration, put
on the app the same way as the house's (doc 11), so the test can set it on
the emulator and nothing in the APK differs between the test and the wall.
That is safe because the address is not what protects the tablet: an APK
from anywhere is installed only if it is signed with the release key
(doc 12).

**Built** (`scripts/update-e2e`, `make update-e2e`, 5 Dec 2026), more simply
than first planned. The fake GitHub runs on the machine running the test,
and `adb reverse` makes it `127.0.0.1:8787` on the emulator: the one address
the app already reaches over plain HTTP, for its own Go core. So no test
certificate authority, no root on the emulator, and the same steps on a
development machine as in CI. It installs the old version as Device Owner,
checks each refusal by the reason the updater logs, then the update: the
new version installed with no tap, started again by itself, back in lock
task, its core healthy. About a minute and a half on a warm machine, plus
the emulator's boot.

## Brought from reconcile-checks and Scanner (in the skeleton milestone)

- `.github/workflows/ci.yml`, `release.yml`, `go-version.yml`;
  `.github/dependabot.yml` (Go modules, Gradle, Actions; weekly, grouped; a
  person merges).
- `Makefile`: `go-check`, `lint`, `fmt`, `test-unit`, `test`, `vuln-check`,
  `sym`, `outline`, `dev-tools`; new: `apk`, `update-e2e`; the person's
  `release-keygen`, `release-send-secret`, `release-status`.
- `scripts/`: `go-test`, `sym`, `releaseversion`; `releasekey` rewritten for
  an APK keystore.
- Dropped: Ed25519 `SHA256SUMS.sig` (doc 12, open question 4), the swap and
  rollback tests, Windows.

**Built** (PR 5 of the plan, 5 Dec 2026):

- `ci.yml`: four jobs side by side. `lint` (vet here and for Android, gofmt,
  tidy, govulncheck); `test` (race tests, the pages' script tests);
  `android` (`make apk`, `make android-lint`); `update-e2e` (on KVM, a fresh
  emulator, `make update-e2e` on this PR's debug builds). `update-e2e` sets
  how long CI takes, about three minutes (6 Dec 2026), so it builds the
  emulator's x86_64 alone, and starts that build before restoring the
  emulator's image from its cache, so the two overlap.
- `release.yml`: the `ready` gate on `release-cert.sha256` and the two
  secrets; the version from `releaseversion`; the checks again; `make
  release-apks`, which builds the release APKs and signs them with
  `scripts/sign-release`; then the gates, the draft, the attached-files gate
  and publish, as reconcile-checks'. The gates: each APK's only signer is the
  certificate in `release-cert.sha256` and `SHA256SUMS` matches; the
  versionCode is the version's and above the last release's; the previous
  release, as published, updates itself to this one in a fresh emulator
  (the first release: installed fresh, it starts healthy, in lock task).
  Rehearsed on this machine with a throwaway key: v0.1.0 to v0.1.1, release
  builds, passed.
- The release's files: `house-tablet-vX.Y.Z-arm64-v8a.apk`,
  `house-tablet-vX.Y.Z-x86_64.apk`, `SHA256SUMS`. No v4 `.idsig`
  signatures: the tablet installs whole files.

**Running** (5 Dec 2026): v0.1.0 released from #8, the first release (it
started healthy as Device Owner in the emulator); v0.1.1 from #12, the first
with the whole gate: the published v0.1.0 refused the four bad releases and
updated itself to v0.1.1 with no tap, both signed with the real key. Each
release run took 5 to 6 minutes from the merge.

What CI's first runs taught, each now fixed and commented where it is:

- **The runner's own NDK.** GitHub's runners export `ANDROID_NDK_HOME`,
  and the Makefile only defaulted it, so CI built the core with an NDK
  other than the pinned one, and Android's lint found the library not
  16 KB aligned. The Makefile now always uses the pinned NDK, and links for
  16 KB pages explicitly (#1).
- **`yes | sdkmanager` fails under pipefail**, once sdkmanager stops
  reading. The licences now come through a process substitution.
- **avdmanager and the emulator disagreed about where virtual devices
  live** on the runner; `scripts/emulator` now sets `ANDROID_AVD_HOME` for
  both (#9).
- **The time was mostly waiting.** The emulator now boots while the APKs
  build (`scripts/emulator launch`, then `await`), an emulator that exits is
  reported at once, and the emulator and its image come from a cache saved
  on main (#11). The update test job on #10, with the overlap: 3 m 51 s, of
  which 71 s was downloading the image the cache now holds.

## The release signing key

Made once, by a person, before the first release, as reconcile-checks'
key: `make release-keygen` makes the key and writes it into `secrets.env`;
save `secrets.env` in the vault; commit `release-cert.sha256` by PR; `make
release-send-secret` sets the GitHub secrets; `make release-status` checks
all of it.

**As built** (`scripts/releasekey`): not a Java keystore but what
`apksigner` takes directly, an RSA 4096 private key (PKCS#8) and its
self-signed certificate (valid 30 years; Android doesn't check expiry, but
nothing is gained by a key that has to be replaced). So no `keytool`, no
keystore password, and the tool is plain Go. `secrets.env` holds both, as
`RELEASE_APK_KEY_B64` and `RELEASE_APK_CERT_B64`; they become the GitHub
secrets `RELEASE_APK_KEY` and `RELEASE_APK_CERT`; `release-cert.sha256` is
the certificate's SHA-256, the digest `apksigner verify --print-certs`
prints. `keygen` refuses to replace a key already in `secrets.env`. Its
tests make throwaway keys, and one checks `apksigner` reads back the same
digest. **Losing it** means the
tablet can't take an update signed by a new key: it would be uninstalled and
provisioned again by hand (doc 04). Agents never make, read or set it.

## Set up once, by a person

The public GitHub repository, `main` protected, the signing key.

## Open questions

1. The emulator gate on every release, or on PRs only (faster deploys)?
   **Agreed** (5 Dec 2026): both. On the PR it runs on APKs signed with a
   throwaway key, and catches a broken updater before the review. On the
   release it is the only test of **what the tablet will actually receive**:
   the previous release and this one, both signed with the real key, which a
   PR's checks never hold. A broken updater can't be fixed by a release, so
   it is worth the few minutes. If the deploy time is too long, the PR run's
   checks are where to cut, not this.
2. Measure the real time once the pipeline runs. The first: #12 merged at
   23:11:23 Central on 5 Dec 2026 (05:11 UTC), v0.1.1 published at about
   23:16:45, five and a third minutes later; the tablet's check every five
   minutes puts it on the wall within about eleven. On the tablet it
   arrived at 00:01:29, fifty minutes after the merge, but only because the
   tablet was off power and asleep (doc 04, "Provisioned"); it installed
   four minutes after it woke. **Merge to release: 5⅓ minutes, measured.
   Release to wall, awake: up to five more, by design; to measure again
   with the tablet on the wall.**

   **Measured on the wall** (6–7 Dec 2026, Central):

   | PR | Merged | Released | On the tablet | Merge to wall |
   |---|---|---|---|---|
   | #52 | 22:16:11 | 22:20:57 | 22:35:55 | 19 min 44 s, at night (doc 04, "Went live") |
   | #53 | 09:44:52 | 09:49:42 | 09:51:32 | 6 min 40 s |
   | #54 | 17:10:12 | 17:15:19 | 17:18:09 | 7 min 57 s |
   | #56 | 17:10:28 | 17:19:32 | 17:23:35 | 13 min 7 s, its release built after #54's |

   Merge to release is about five minutes; by day the tablet then has it
   within two to four, inside the five minutes its check allows. Two
   merges close together release one after the other, so the second
   waits for the first. **Answered: under ten minutes by day; at night,
   when the tablet sleeps, it can take longer.**
