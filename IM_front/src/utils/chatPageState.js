// Keep drafts separate across conversations, recycled rows and repeated widgets.
export class ChatPageState {
  constructor(wrap = value => value) {
    this.wrap = wrap
    this.states = new Map()
  }

  get(scope, row, widget, factory) {
    const key = JSON.stringify([scope, row, widget])
    if (!this.states.has(key)) this.states.set(key, this.wrap(factory()))
    return this.states.get(key)
  }

  clear() { this.states.clear() }
}
