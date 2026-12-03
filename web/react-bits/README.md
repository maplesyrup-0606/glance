# React Bits components

Glance itself doesn't use React. Components from [React Bits](https://reactbits.dev) are copied here
unmodified and bundled with Preact (a ~10 KB React-compatible runtime) into standalone scripts under
`internal/glance/static/js/vendor/`, which `static/js/effects.js` loads on demand.

| Component | Source | Output |
| --- | --- | --- |
| SoftAurora | `src/SoftAurora.jsx`, React Bits commit in `src/.react-bits-commit` | `soft-aurora.js` |

Rebuild after changing anything here:

```sh
npm ci && npm run build
```

React Bits is licensed MIT + Commons Clause (`LICENSE-react-bits.md`): fine to use as part of an
application, but the components themselves must not be sold or redistributed on their own.
