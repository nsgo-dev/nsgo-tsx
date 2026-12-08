### Fixed

- Guard deep `Function.prototype.bind` chains on moejs so `new` and `Reflect.construct` throw a catchable `RangeError` instead of exhausting the call budget (#34 by @oneo-me).
