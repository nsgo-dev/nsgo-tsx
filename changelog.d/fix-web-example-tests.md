### Fixed

- Run `tsxtest` async steps and promise reactions on the browser event loop under `-target web` instead of hanging with pending test promises (#25 by @oneo-me).
