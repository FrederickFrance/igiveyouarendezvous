// The planner runs in this worker, so that the page stays responsive while
// it searches: the Go program, compiled to WebAssembly, sets the global
// function igiveyouarendezvous (cmd/igiveyouarendezvous/main_js.go).
importScripts("wasm_exec.js");

const go = new Go();

// exited settles when the Go program ends, which it only does when it
// fails: a panic in a goroutine of the search ends it, where the recover of
// the call does not reach. The call would then never answer.
let exited;

const ready = (async () => {
  let result;
  try {
    result = await WebAssembly.instantiateStreaming(fetch("igiveyouarendezvous.wasm"), go.importObject);
  } catch {
    // A server that does not send the type application/wasm.
    const response = await fetch("igiveyouarendezvous.wasm");
    if (!response.ok) {
      throw new Error(`igiveyouarendezvous.wasm: ${response.status} ${response.statusText}`);
    }
    result = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
  }
  exited = go.run(result.instance); // goes on once main waits for calls
  // The release comes from the program, so that the footer of the page can
  // never claim a version the planner is not.
  postMessage({ type: "ready", release: self.igiveyouarendezvousRelease });
})().catch((error) => postMessage({ type: "failed", message: String(error) }));

onmessage = async (event) => {
  await ready;

  const { problem, args, inputs } = event.data;
  const ended = { output: "", files: {}, error: "the planner stopped on an internal error", ended: true };
  let result = ended;

  // Ended already (a goroutine of an earlier call failed after it
  // answered), the program cannot be called: that is said too.
  if (!go.exited) {
    try {
      result = await Promise.race([
        self.igiveyouarendezvous(
          problem,
          args,
          inputs,
          (line) => postMessage({ type: "line", line }),
          (text, plan, table, page) => postMessage({ type: "best", text, plan, table, page }),
        ),
        exited.then(() => ended),
      ]);
    } catch (error) {
      result = { ...ended, error: `${ended.error}: ${error}` };
    }
  }

  postMessage({ type: "done", result });
};
