// Gives an extension the API object of its host: api's values, and methods that call the host over the sandbox's host channel.
function (api) {
  const { host } = require("nsgo");
  const exports = __nsgo_exports;
  const functions = [];
  const encode = (v) => {
    if (typeof v === "function") {
      let id = functions.indexOf(v);
      if (id < 0) id = functions.push(v) - 1;
      return { [api.functionKey]: id };
    }
    if (Array.isArray(v)) return v.map(encode);
    if (v && typeof v === "object" && [Object.prototype, null].includes(Object.getPrototypeOf(v))) {
      return Object.fromEntries(Object.entries(v).filter(([, x]) => x !== undefined).map(([k, x]) => [k, encode(x)]));
    }
    return v === undefined ? null : v;
  };
  const object = api.values;
  for (const name of api.methods) {
    const path = name.split(".");
    const last = path.pop();
    let at = object;
    for (const key of path) at = at[key] || (at[key] = {});
    at[last] = (...args) => host.call(api.prefix + "call." + name, args.map(encode));
  }
  const freeze = (o) => {
    for (const v of Object.values(o)) if (v && typeof v === "object") freeze(v);
    return Object.freeze(o);
  };
  freeze(object);
  host.on(api.prefix + "invoke", ({ function: id, call, args }) => {
    const answer = (reply) => host.post(api.prefix + "result", { call, ...reply });
    const failed = (e) => answer({ error: { message: String((e && e.message) ?? e), code: e && e.code ? String(e.code) : "" } });
    try {
      Promise.resolve(functions[id](...args)).then((v) => answer({ value: v === undefined ? null : JSON.parse(JSON.stringify(v) ?? "null") })).catch(failed);
    } catch (e) {
      failed(e);
    }
  });
  const out = Object.assign({}, exports);
  if (typeof exports[api.view] === "function") out[api.view] = (props) => exports[api.view]({ ...props, host: object });
  out[api.activate] = () => {
    if (typeof exports.default !== "function") throw new TypeError("the extension's entry has no default export to activate");
    const result = exports.default(object);
    return result && typeof result.then === "function" ? Promise.resolve(result).then(() => null) : null;
  };
  __nsgo_exports = out;
}
