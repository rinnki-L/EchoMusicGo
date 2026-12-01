# OpenCC dictionaries (bundled data)

These text dictionaries power `internal/opencc` (pure-Go 简繁 conversion).

- Base dictionaries (STCharacters/STPhrases, TSCharacters/TSPhrases, TWVariants/TWPhrases,
  HKVariants/HKPhrases) are taken from the **`opencc-fmmseg` 0.12.0 crate's** bundled
  `dicts/` — the exact dataset the upstream Rust `echo-opencc` crate uses, so profile
  output matches upstream test vectors byte-for-byte.
- `TWVariantsRev.txt` / `TWVariantsRevPhrases.txt` are the app's own reverse-variant
  dictionaries from `crates/echo-opencc/dicts/` (generated per BYVoid/OpenCC
  reverse-prefer rules), used only by the `s2t-variants` profile.
- Data origin: [BYVoid/OpenCC](https://github.com/BYVoid/OpenCC), **Apache-2.0**.
  See `LICENSE` in this directory. These are data files, not code dependencies.
