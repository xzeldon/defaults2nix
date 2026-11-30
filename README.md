# `defaults2nix`

Convert macOS `defaults` output to Nix, for nix-darwin and Home Manager.

## Install

```bash
nix run github:joshryandavis/defaults2nix -- com.apple.dock
nix profile install github:joshryandavis/defaults2nix
```

For `-system` settings, run with `sudo`.

## Usage

```
defaults2nix [flags] [domain]
```

Flags must come before the domain. A domain that does not exist gives `{}`, so check
the name with `defaults domains`.

```bash
# One domain, to stdout or a file
defaults2nix com.apple.Safari
defaults2nix -out safari.nix com.apple.Safari

# One ByHost domain
defaults2nix -currentHost com.apple.controlcenter

# Every domain in one file, dropping dates, UI state and UUIDs
defaults2nix -all -filter dates,state,uuids -out clean.nix

# Full host dump: one file per domain, for each scope
defaults2nix -split -filter dates,state,uuids -o dump/user
defaults2nix -currentHost -split -filter dates,state,uuids -o dump/byhost
sudo defaults2nix -system -split -o dump/system
```

`-o` is an alias for `-out`.

| Flag | What it does |
| --- | --- |
| `-all` | Convert every domain |
| `-split` | Write one Nix file per domain into `-out` |
| `-out`, `-o` | Output file, or directory with `-split` |
| `-currentHost` | Read ByHost preferences for this Mac |
| `-system` | Read system preferences in `/Library/Preferences`; usually needs `sudo` |
| `-filter` | Comma-separated values to drop: `dates`, `state`, `uuids` |

`-currentHost` and `-system` work with a domain, `-all` and `-split`, and cannot be
combined. Without them, the tool reads the current user's preferences.

`-split` names files after the domain: leading dots are removed, other dots become
dashes and spaces become underscores. `com.apple.Safari` becomes
`com-apple-Safari.nix`, and `.GlobalPreferences` becomes `GlobalPreferences.nix`.

## Filters

Filters are heuristics. They aim at values that make a config noisy, and they can
drop something you wanted, so read the output.

- **dates**: every `<date>` value; strings in `2026-11-06 14:42:34 +0000`,
  `2026-11-06T14:42:34Z`, `2026-11-06`, `Sat, 21 Feb 2026 21:31:29 GMT` or
  `11/29/2026, 18:17:04` form; and numbers of 100000000 or more (by absolute value)
  under a key whose name has a time word, such as `LastUpdateCheckTime` or
  `support_ts`. Smaller numbers are durations or settings and stay: `PollTime = -1`.
  A time word must be a whole word of the key: `updateChannel` and `timerEnabled`
  stay. A bool, or a string that is not a date, always stays.
- **state**: window frames, split view geometry, toolbar layout, caches. A bool
  under a cache key, such as `usesPageCache`, stays.
- **uuids**: UUID values and keys, and `_` + 32 hex digit identifiers.

Binary data (`<data>`) is always dropped. So are strings, dates and keys with
control characters that XML cannot hold; each one is reported as a warning.

## Input and output

The tool reads the XML plist that `defaults export DOMAIN -` prints.

```xml
<dict>
    <key>AutoFillCreditCardData</key>
    <true/>
    <key>HomePage</key>
    <string>https://www.apple.com/startpage/</string>
    <key>FrequentlyVisitedSites</key>
    <array>
        <dict>
            <key>Title</key>
            <string>Example Site</string>
            <key>Score</key>
            <real>42.5</real>
        </dict>
        <string>Simple String Item</string>
    </array>
</dict>
```

```nix
{
  AutoFillCreditCardData = true;
  HomePage = "https://www.apple.com/startpage/";
  FrequentlyVisitedSites = [
    {
      Title = "Example Site";
      Score = 42.5;
    }
    "Simple String Item"
  ];
}
```

Types come from the plist: `<integer>` becomes an int, `<real>` a float that always
has a dot (`72` becomes `72.0`), `<true/>` and `<false/>` a bool, and `<string>` and
`<date>` a string. Keys that Nix cannot take bare are quoted.

## Use it

```nix
# nix-darwin
system.defaults.CustomUserPreferences."com.apple.Safari" = import ./configs/com-apple-Safari.nix;

# Home Manager
targets.darwin.defaults."com.apple.Safari" = import ./configs/com-apple-Safari.nix;
```

## Development

```bash
nix develop -c go test ./...
nix build
```

The flake takes its version from `version.txt`; refresh the inputs with
`nix flake update`.

`nix build` reads the git tree, so new files must be staged to be built.

## Limitations

Binary data (`<data>`) is dropped, because Nix has no type for it. A system domain
that only root can read fails without `sudo`, and the tool reports it.
