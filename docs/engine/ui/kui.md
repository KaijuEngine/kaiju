# Native Kaiju UI documents

See the [foundation and regression checks](foundation.md) for the shared editor, automation and runtime architecture.

A `.kui` file describes a screen or component. Use the same file in UI Studio,
headless automation and the game. Version 1 accepts a single
`<kui version="1">` element containing declarations followed by one
`<body key="root">`. The minimal document is available as `kui.Blank`.

## A working screen

Save this as `Content/UI/Crew.kui`. The declarations supply the data contract
and the names of Go callbacks. The stylesheet uses Kaiju CSS.

```html
<kui version="1">
  <prop name="crew" type="list"/>
  <action name="selectMember"/>
  <style>
    :root { --accent: #87ead0; }
    .crew { display: flex; flex-direction: column; gap: 8px; }
    .member { color: white; background-color: #13243a; padding: 12px; }
    .member:hover { color: var(--accent); }
    .member[data-variant="leader"] { border: 2px solid var(--accent); }
  </style>
  <body key="root" class="crew">
    <button key="member" class="member" repeat="crew" by="id"
            if="item.visible" variant="{item.role}" data-id="{item.id}"
            onclick="selectMember">{item.name}</button>
  </body>
</kui>
```

Use this sample data in Studio or pass it as the data object to automation.

```json
{
  "crew": [
    {"id":"a17", "name":"Jia", "role":"leader", "visible":true},
    {"id":"g53", "name":"Mira", "role":"pilot", "visible":true}
  ]
}
```

In Go, import `kaijuengine.com/engine/ui/kui` and
`kaijuengine.com/engine/ui/markup/document`. Pass your initialized UI manager,
the screen content ID, the data and a map of handlers.

```go
doc, err := kui.Load(manager, crewScreenID, data,
    map[string]func(*document.Element){
        "selectMember": func(button *document.Element) {
            selectMember(button.Attribute("data-id"))
        },
    })
if err != nil {
    return err
}
// Keep doc while the screen is open. Call doc.Destroy() when it closes.
```

Binding takes a snapshot at construction. An update to a Go variable alone
does not change an existing document. Use the normal document APIs for live
updates or load a fresh document. `Load` checks all declared callbacks and
selected texture IDs before creating controls. Previewing a document does
not run game handlers.

## Data and identity

- Give every element in the body a unique `key` within its own file. Start
  with a letter or underscore, then use letters, numbers, underscores and
  hyphens. Use separate, globally unique HTML `id` attributes only where
  needed. Duplicate HTML IDs in expanded content fail compilation.
- Props accept `string`, `integer`, `number`, `bool`, `texture`, `object`, `list`,
  or `enum`. A scalar
  `default` is optional. Other inputs are required. Data must be JSON
  serializable and object keys are case sensitive. Use JSON field tags on
  Go structs to match your bindings.
- Separate enum options with commas, as in
  `<prop name="difficulty" type="enum" values="Easy, Medium, Hard, Hell on Earth" default="Hell on Earth"/>`.
  Surrounding whitespace is trimmed and internal spaces are preserved. Each
  option must be nonempty and unique. Defaults and supplied values must match
  an option exactly, including case. A comma always separates options.
  Without a comma, KUI reads whitespace-separated options for compatibility
  with declarations such as `values="small medium large"`.
- Use `{field}` or `{field.nested}` in text and attributes. A boolean attribute
  such as `disabled="{busy}"` is omitted when false. Names after `if`,
  `repeat` and `by` are plain field paths without braces. CSS stays static.
- Each list item must be an object. The field named by `by` must contain a
  unique nonempty string or number. `item` refers to the innermost repeated
  object. Reordering the crew keeps each member's rendered path, such as
  `root/member[a17]`. An `if` on a repeated element runs for each item.
- `variant` emits `data-variant` for CSS selectors. Event attributes accept
  a single declared callback name. Use data attributes to pass item IDs.
- Styles can use project texture IDs in `url(...)`. An image's `src` accepts
  a texture ID or a single binding to one. Reference shared stylesheets with
  `<style src="stylesheet-id"></style>`. Replace example IDs with actual
  content IDs. File paths, external URLs, includes, scripts and executable
  template expressions are unavailable.

## Component composition

Create a second file with this content and import it into the project.

```html
<kui version="1">
  <prop name="title" type="string"/>
  <body key="card" class="crew-card">
    <h2 key="heading">{title}</h2>
    <slot key="action" name="footer">No actions</slot>
  </body>
</kui>
```

Replace the first screen's button with this component instance, substituting
the second file's content ID for `card-id`.

```html
<use key="member" src="card-id" repeat="crew" by="id"
     if="item.visible" variant="{item.role}" title="{item.name}">
  <button key="select" slot="footer" class="member"
          data-id="{item.id}" onclick="selectMember">Select</button>
</use>
```

The card receives only its declared props. A supplied slot child keeps the
caller's bindings. Omit `name` on a slot to accept children without a
`slot` attribute. A slot's contents provide the fallback when nothing is
supplied. The instance, component body and slot each produce a `div`.
The `class` and `style` attributes on `use` style its instance wrapper.
They are reserved and cannot be used as component property names.
Style the instance variant with a descendant selector such as
`[data-variant="leader"] .member`.

All styles participate in the same cascade. The screen's styles come first,
then component styles in depth-first order of first use. Each external
stylesheet is included once. Use component-specific classes to avoid
unintentional matches.

## Inspection and limits

`kui.Parse` reports byte ranges in the original UTF-8 source, including
branches that are currently hidden. `kui.Compile` accepts a content-ID
resolver and produces static standards-mode markup, dependencies, required
handlers, selected assets and source locations for expanded nodes. Match
rendered elements using `data-kui-path`. Component source IDs and keys identify
definitions independently of their instances.

Version 1 limits each source and data sample to 256 KiB, combined dependency
sources and generated markup to 1 MiB each, dependencies to 64, depth to 64,
nodes to 2,048 and expansion steps to 16,384. Syntax and binding checks do
not establish whether the rendered result meets a layout requirement.
