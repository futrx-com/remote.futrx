# Guardrails

They stop what is broken, unsafe or hard to maintain. Each message says what to do. Fix the code; if a rule is wrong for this app, change it in its own commit and say why. `rules.json` holds the numbers and allowed packages.

| Rule | Why |
|---|---|
| **layers**, **cycles**, **modules** | Any part can change without breaking the rest |
| **unused**, **names**, **size** | Files stay findable and do one thing |
| **types**, **init**, **environment**, **stopping** | Nothing happens where nobody looks for it |
| **sql**, **tables** | Fixed SQL in `storage`, and one owner per table |
| **secrets**, **html**, **programs** | Keys don't leak, text never becomes code, other programs have limits |
| **timers**, **push** | One schedule for everything on a clock |
| **network**, **browser**, **messages** | One place knows about lost connections and what each phone can't do |
| **packages** | Every package costs memory and download |
| **colors**, **icons**, **react**, **styles**, **motion** | One place to change them, readable and smooth on phones |
| **screens**, **pwa**, **access** | Opens by address, installs everywhere, works with keyboard and screen reader |

`baseline.json` lists known exceptions. It only gets shorter: `./app check --prune`.
