# The runtime

How a bundle becomes NSGo elements: the reactive runtime, Go components, classes and functions as TSX sees them, and the modules TSX imports.

## The runtime

`tsx.App(name, bundle)` returns the app function `nsgo.Run` and `nsgotest.Start` take: it runs the bundle in a moejs realm on the engine goroutine, and what `mount` renders is the app. JS reaches the graph through the root scope; `core` gives what JS creates to the innermost running owner, as NSH's graph does.

- A node is a JS object over a `core.Element`, with YNode's methods (`focus`, `scrollTo`, `scrollToIndex`, `measure`, the web view's and the video's) as Go methods the VM names in lower camel case; each reaches its view through a `core.Ref`.

  `measure` resolves after the turn's commit with `Ref.Frame` and `Ref.Bounds`.
- Host elements are made detached, their props set one at a time. Dynamic children are a render effect reconciling the nodes it inserted with Solid's `reconcileArrays`, as `dom.rs` does.

  Props decode into `core`'s element structs: an NSH prop sets the field of the same meaning; a prop `core` lacks is added to `core`, so Go apps gain it too; one not decoded is logged once. A prop set to `undefined` makes the element's props again from the others.
- A failure of what JS calls is an `Error`, or the built-in error a `tsx.JSError` names (`TypeError`, `RangeError`), with a stable `code` (`core.ErrorCode`, NSH's `codes`): `core.Error`'s, the storage quota's, a host's and I/O's, with `permission` and `resource` where a capability refused it.
- Style objects decode every NSH style key into `core.Style`: colors through `core.ParseColor` (`oklch()` and `color-mix()` included), shadows, gradients, filters and positions through `core`'s CSS parsers, `env()` and `calc(env() + …)` in paddings and margins, transform steps, transitions and keyframes.

  An animated node in `opacity`, a color or a transform step binds `Style.Animated`. A number that is not finite leaves its key unset.
- `ios`, `android`, `desktop` and `web` props set their keys where they apply (the web takes `desktop`'s too in the desktop idiom), clearing the keys an object no longer has.
- `core.Text` takes spans, so the runtime merges a `<Text>`'s raw text and nested `<Text>`s into its spans and makes other elements attachments.
- A node is released with the owner it was made under. NSH releases one when QuickJS collects it; Go's collector cannot see that only the tree's handler closures still hold it.
- An exception is a panic `core` recovers: an `ErrorBoundary` above shows its fallback, else the host reports it with the stack mapped to `.tsx` lines.
- moejs runs promise jobs as the outermost call returns, so what Go settles later (an animation's end, a host's answer, `fetch`) resolves inside a call into JS (`inJS`).

  `setTimeout`, `setInterval`, `requestAnimationFrame` and `queueMicrotask` run on the engine goroutine through `Scope.AfterFunc` and `RequestAnimationFrame`.

### Go components

The primitives that are not `core.Element`s (`Overlay`, `WebView`, `Video`, `List`, `Canvas`, `Dialog`, `InputAccessoryView`) and every Go component are faces (`face.go`): a function making the Go value of a node's props, run in a `core.Dynamic`. What it reads of the props as it makes the value is tracked, so a change makes the component again; what it hands the component as a function (`StyleFunc`, `Open`) the component follows itself, and handlers look the current function up as they run.

A host tag's props are signals set one at a time and its component is made as the node is first inserted; a component's are the props object compiled JSX passes, made as it is inserted too, so it knows the components around it. Its children and slots are regions made as `core` renders them (`lazy`), under the Go component's scope, so its context reaches them, as JSX children are made where they show.

`tsx.Register(module, components, options...)` makes Go components importable: each exported field is a prop, read by its type (`goface.go`):

- `func() T` follows the prop as it changes; a plain `T` is read as the component is made. `X` beside `XFunc` is one prop, `XFunc` following it.

  Plain undefined props are absent; a reactive getter stays installed while undefined and reads its `Default` value, the type's zero otherwise, without remounting. `Default("Max", float64(100))` gives a slider its default range, and Video's undefined volume reads 1.
- `func(...)` without results is an event, its arguments given to the handler as NSH's objects; `func(...) core.Node`, with or without a leading `*core.Scope`, renders what the prop's function returns, its getters read as the region renders.
- `core.Node` is a slot, `[]core.Node` named `Children` the children, `Class` and `Style` the element's classes and its style with the state styles, `XClass` and `XStyle` a part's, `Ref` a `*core.Ref` or the component's own ref, whose methods the `ref` prop gets, as NSH's: with the component's `node`, and what a method returns in a promise.
- Props are the fields in lower camel case; `Label` is `accessibilityLabel`, `Hint` `accessibilityHint`, `XLabel` `xAccessibilityLabel`, and a bool `NoX` the prop `x` negated, true unless set.

  `Rename` gives another name, and `Flag` a choice of names a bool field reads (`DiffView`'s `layout`, `Unified`). `Omit` leaves a field out, and `Preset` leaves it out set to a value, as `TextView`'s typography and the `Editor`'s look of diagnostics are NSH's in TSX.
- `Enum` names an integer type's values; `Union` names the members of an interface type by the type tag their objects carry (`{ type: "paragraph" }`); slices are arrays, `*regexp.Regexp` a pattern, and structs data objects whose keys are their fields in lower camel case.

  `Fields` names a struct's fields NSH names otherwise, and `Shape` gives a type a JS shape of its own both ways (an editor's context-menu event's `x` and `y`, a sort's `direction`, a dock layout's nodes typed `split` and `tabs`).

`tsx.RegisterFunctions(module, funcs)` makes Go functions importable the same way, as an embedding app's UI set exports its functions: arguments convert to their parameters, a non-nil error result throws. A leading `*core.Scope` is the bundle's, and the call runs with it as the owner, tracked as the caller is, so `Key.Use` finds what the bundle's scope provides even when JS runs in a host's render (a lazy region's) under the host's owner. `tsx.RegisterStatics` hangs functions on a registered component, as NSH's `TextView.parse`.

`tsx.RegisterClass[T](module, name, tsx.Class[T]{New, Getters, Statics})` makes `*T` a class, NSH's `#[class]` (`rust-classes.md`): `New` is the constructor, `*T`'s exported methods its methods in lower camel case, `Getters` the methods read as properties with `SetX` as `X`'s setter, and `Statics` functions on the class. A JS object holds its `*T`, one object per instance while it lives (a table of weak pointers), and `dispose()` or `[Symbol.dispose]` lets it go, calling `Close` when `T` has one; the object throws after.

A parameter `*T` takes an instance, a `TypeError` naming the member and the parameter otherwise, and a result `*T` gives one. Calls of classes and functions share one path (`callGo`), as NSH's `call.rs`:

- One whose Go function takes a `context.Context` first is async: its arguments convert in the JS call, it runs on a goroutine of its own and JS gets a promise, settled on the engine goroutine; the context ends with the app.

  Every other call runs in the JS call, as NSH's synchronous members do. A trailing error, or a panic, throws or rejects with an `Error`.
- A JS function a synchronous call gets runs in place when Go calls it.

  One an async call gets runs on the engine goroutine: a func without results is posted, NSH's `Callback::post`, and one with results waits for them, and for a promise the function returns to settle, NSH's `call_async`.
- `.nsgo/types` declares each class with its members, `Promise<T>` for an async call, and parameters as `argN`, since Go keeps no parameter names.

  `nativeModule(specifier)` gives a module's exports without an import, NSGo's own or a registered one, the object an import gives, and a `ReferenceError` where none is.

Registration finds a Go type's exported fields and methods by reflection, and calls a method by its index (`goface.go`, `classes.go`, `messages.go`), as the native adapter does for a Go value it is handed (`moejs_reflect.go`). A `reflect.Type.Method`, `Value.Method` or `MethodByName` with an argument the linker cannot know turns off its dead method elimination for the whole program: every exported method of every type that may reach an interface stays, those of the app's other dependencies included, and not only the registered types'.

So linking `tsx` and `pkg` grows a stripped binary (`-trimpath -ldflags='-s -w'`) by about 20 MB, about a third: 21.3 MB on linux/amd64, 21.7 MB on windows/amd64 and 19.9 MB on darwin/arm64 for the app measured in #839. moejs itself reflects on no method, so generated registration tables, and Go values made objects through them rather than by reflection, would let the linker drop the rest; moving from goja to moejs alone made `examples/tasks` about 0.5 MB larger (41.4 MB on darwin/arm64, 44.5 MB on linux/amd64).

Every event passes one object, as NSH's do (`api-naming.md` (Payloads)). `tsx.Event` names its fields, as NSH's `#[args]` (`Event("OnOpenChange", "open", "reason")`). Without one, an event struct goes as it is, `Bounds` as `{ bounds }` and another value as `{ value }`; several arguments need the names, and `Register` panics without them, since Go keeps no parameter names.

`nsgo/base` registers `base`'s components this way (`base.go`), with NSH's names where `base`'s differ and a few props shaped otherwise (`DataTable`'s `data`, `nsgo/base/plot`'s `data` and what its marks read of it (`plot.go`), `DockArea`'s `panels`, a list by `id`, and `renderPanel`'s `{ id }`). `List` is written out (`baselist.go`), each's items as `<List>`'s and its choices the props `selected` or `defaultSelected`, `onSelectedChange` and `multiple`, since JS has no `Selection`.

A component's host props, NSH's `ComponentHostProps`, are its fields: `class`, `style`, `testID`, and `onLayout` and `tooltip` on each component whose root is a view of its own, which take a `core.View`'s. `ResizablePanel` is a part: its call is a value its group collects from its children. The navigation (`createNavStack`, `NavStack`, `NavPage`, on `base.Nav`), `Dialog`, `AlertDialog`, `ToastManager` and `ToastStack` are written out.

`TextView`, `Editor`, `DiffView`, `RichEditor` and `Terminal` link packages other apps should not, so `textview`, `editor`, `diff`, `richeditor` and `terminal` register them for an app that imports them; `Terminal` starts its session from its props (`command`, `conn`, `cursor`), a change of them starting another, while its view's (`theme`, `fontSize`, the key bar's) follow, and its ref copies, pastes and reads the title and directory; `richeditor` adds the rich editor's sessions, commands and extensions ([rich editor](https://github.com/nsgo-dev/nsgo/blob/main/docs/architecture/richeditor.md#tsx)), and `ui/richeditor` its styled form in `nsgo/ui`.

### Styled components

`ui` gives TSX `ui`'s components as `nsgo/ui`, so a TSX app looks as a Go app does with no second implementation: an app imports it for its effect; a theme of its own needs `ui`'s roles, as `core.DefaultTheme` and `ui.WarmDuskTheme` have. Each takes its Go fields as props, by `tsx.Register`; generic components take string values, and `Input` and `Field`, defined on `base.Input`, take its fields. What Go holds in Go values TSX holds in props: a `List`'s and a `Tree`'s selection are lists of keys, a `Tree`'s items are data, and the ref of `Toasts` shows them.

`TextView` and `DiffView` here are `ui`'s forms, which take `Options` from `textview` and `diff`. `ui/chat` gives `ui/chat` as `nsgo/ui/chat`, with `ConversationState` a class its transcript, turns and composer share (`new ConversationState()`: a Go constructor or function taking a leading `*core.Scope` gets the app's).

An icon prop takes a name `ui.Icons` gave or an SVG document. An app lists the Lucide icons it uses, as `lucide` keeps no table of them, so the others stay out of its binary. `tsx.Convert` gives a Go type a JS form that need not be an object, as these icons and dates are: `base.DateValue` is `DatePickerValue`'s strings and `base.TimeOfDay` a string, in data objects and events too. In a data object a `func() T` takes a plain `T`.

### Modules

- `nsgo`: the reactive API, `mount`, `context`, `split`, `ErrorBoundary`, `resource`, the primitives (the shader elements among them, whose WGSL `core.CompileWGSL` compiles: `shader.go`; a page's and a dialog's `transitionShader` too), the environment's accessors, `token`, animation (`createAnimatedValue`, `AnimatedNode`, `AnimatedValue`, `Animated`, `Easing`, `LayoutAnimation`, `createMotion`, `motions`, on `core`'s animated nodes and animations), `PanResponder` and the responder props (on `core.Responder`, whose `OnTerminationRequest` asks), Canvas 2D (recording into the `core.Drawing` its `Draw` gets, animated arguments bound), `Keyboard`, `keymap`, `Clipboard` (whose `readImage` rejects an image it cannot read), `Storage`, `Picker` (whose `takePhoto` is `core.TakePhoto`'s), `Speech` (on `core.StartSpeech`), `Notifications` (on core's notifications), `AuthSession` (on `core.AuthSession`), `openUrl`, `announce`, `setAccessibilityFocus`, `nativeComponent` and `host`.
- `host` reaches the embedding app through the [host channel](https://github.com/nsgo-dev/nsgo/blob/main/docs/architecture/embedding.md#the-host-channel): `call` (a promise of the handler's answer), `post`, `on` and `params`.
- The web APIs (`web.js` over Go's `net/http`, UTF-8, base64 and URL parsing): `fetch`, `Headers`, `Request`, `Response`, `URL`, `URLSearchParams`, `TextEncoder`, `TextDecoder`, `AbortController`, `Event`, `EventTarget`, `Blob`, `File`, `FormData`, readable, writable and transform streams, `structuredClone`, `atob`, `btoa` and `performance`.

  `fetch` reads `http`, `https`, `data:` and `file:` URLs.
- `nsgo/mobile` and `nsgo/desktop` are importable everywhere; where they do not apply their calls do nothing and their components render nothing.
- `nsgo/gamepad` exposes connected game controllers (`pads`, reactive on connect/disconnect), per-frame snapshots (`state`), capability/platform availability (`supported`), and the W3C Standard Gamepad index constants (`Button`, `Axis`), held to the `gamepad` capability (`core.AccessGamepad`).
- `nsgo/audio` exposes the audio package's sounds on `Scope.LoadSound` (`loadSound`, a URI only, and `supported`) with a handle for each playback, held to the `audio` capability (`core.AccessAudio`).

  It has no limit setter: a package's scope is restricted, so core keeps its sounds within NSH's default quotas whatever `audio.SetSoundLimits` set, and a load past one rejects with `ERR_NSH_QUOTA_EXCEEDED` and the reason `quota-exceeded`. It has no `AudioPlayer` yet ([roadmap](https://github.com/nsgo-dev/nsgo/blob/main/docs/roadmap.md#games)).
- `nsgo/updater` exposes Go's `updater` package (`checkForUpdate`, `checkInBackground`, `checkDaily`, `capability`, `status`, `setAutomaticChecks`, `setAutomaticDownloads`, `setChannel`) on the same platform updaters ([updates](https://github.com/nsgo-dev/nsgo/blob/main/docs/architecture/updates.md)).

  Like `nsgo/desktop` and `nsgo/web`, it is withheld from `SandboxModules` by default because update checks, installs, restarts and updater preferences act on the host app; hosts opt a sandbox in through `Sandbox.Modules`.
