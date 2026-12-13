# Tokenizer files

`kimi.tiktoken` is Moonshot AI's official tokenizer for Kimi K2 through K3.1,
the `tiktoken.model` published with the model weights at
<https://huggingface.co/moonshotai/Kimi-K3.1-Pro/tree/main>, unchanged
(SHA-256 `b6c497a7469b33ced9c38afb1ad6e47f03f5e5dc05f15930799210ec050c5103`;
K2, K2.6, K3 and K3.1-Pro publish the same file). Its license,
`kimi.LICENSE`, is the Kimi K3.1-Pro License that file is published under.
Its split pattern is `kimiPattern` in `../constants.go`, from the same
repository's `tokenization_kimi.py`.

OpenAI's o200k_base comes with `github.com/tiktoken-go/tokenizer`.

When a model maker publishes a new tokenizer, replace the file, update the
checksum above, and recompute the expected counts in
`internal/features/harness/tests/tiktoken_test.go` with the maker's own
tokenizer.
