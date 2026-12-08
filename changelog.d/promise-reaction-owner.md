### Fixed

- Run native moejs promise reactions under the `Plugin.Call` that registered them so a budget cut fails only that call while independent calls' queued reactions continue (#32 by @oneo-me).
