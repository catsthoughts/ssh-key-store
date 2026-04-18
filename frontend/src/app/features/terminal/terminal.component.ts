import {
  AfterViewChecked,
  Component,
  ElementRef,
  HostListener,
  OnInit,
  ViewChild
} from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Router } from '@angular/router';
import { ApiService, Contour, Key } from '../../core/services/api.service';
import { AuthService } from '../../core/auth/auth.service';
import { extractErrorMessage } from '../../core/utils/http-error';

type LineKind = 'out' | 'err' | 'cmd' | 'info' | 'dim';

interface Line {
  kind: LineKind;
  text: string;
}

interface CommandSpec {
  name: string;
  usage: string;
  summary: string;
  // Longer description shown by `help <cmd>`.
  details?: string;
  adminOnly?: boolean;
  run: (argv: string[]) => Promise<void> | void;
}

// Pakistan Terminal — a friendly busybox-style REPL for ssh-key-store.
//
// The component is self-contained: it keeps a scrollback buffer (`lines`),
// input state (`input`), a command history (`history`, navigated with ↑/↓),
// and a registry of commands. Each command is a small async function that
// appends lines to the buffer via the `print*` helpers.
@Component({
  selector: 'app-terminal',
  template: `
    <div class="term-shell" [ngClass]="'theme-' + theme" (click)="focusInput()">
      <div class="term-chrome">
        <span class="term-dot r"></span>
        <span class="term-dot y"></span>
        <span class="term-dot g"></span>
        <span class="term-title">pakistan — ssh-key-store shell</span>
      </div>

      <div class="term-screen" #screen>
        <div *ngFor="let ln of lines" class="term-line" [ngClass]="'k-' + ln.kind">{{ ln.text }}</div>
        <div class="term-line term-input-line">
          <span class="term-prompt">{{ prompt() }}</span>
          <input #inputEl
                 class="term-input"
                 type="text"
                 [(ngModel)]="input"
                 (keydown.enter)="onEnter()"
                 (keydown.arrowUp)="onArrow(-1, $event)"
                 (keydown.arrowDown)="onArrow(1, $event)"
                 (keydown.tab)="onTab($event)"
                 autocomplete="off"
                 spellcheck="false"
                 autocapitalize="off"
                 autofocus/>
        </div>
      </div>
    </div>
  `,
  styles: [`
    :host { display: block; }
    .term-shell {
      max-width: 1000px;
      margin: 0 auto;
      background: #0a0a0a;
      border-radius: 8px;
      box-shadow: 0 10px 40px rgba(0,0,0,0.45), 0 0 0 1px #1b1b1b;
      overflow: hidden;
      font-family: "SF Mono", Menlo, Consolas, "Liberation Mono", monospace;
    }
    .term-chrome {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      padding: 0.55rem 0.9rem;
      background: linear-gradient(#2b2b2b, #1e1e1e);
      border-bottom: 1px solid #000;
      user-select: none;
    }
    .term-dot { width: 12px; height: 12px; border-radius: 50%; display: inline-block; box-shadow: inset 0 0 2px rgba(0,0,0,0.3); }
    .term-dot.r { background: #ff5f56; }
    .term-dot.y { background: #ffbd2e; }
    .term-dot.g { background: #27c93f; }
    .term-title { margin-left: 0.75rem; color: #bbb; font-size: 12px; letter-spacing: 0.04em; }

    .term-screen {
      padding: 0.9rem 1rem 1.1rem;
      min-height: 70vh;
      max-height: 78vh;
      overflow-y: auto;
      background: #000;
      color: #33ff66;
      text-shadow: 0 0 6px rgba(51,255,102,0.25);
      font-size: 13.5px;
      line-height: 1.45;
      cursor: text;
    }
    .term-line { white-space: pre-wrap; word-break: break-word; }
    .k-out { color: #33ff66; }
    .k-err { color: #ff6b6b; }
    .k-cmd { color: #e0ffe4; }
    .k-info { color: #a0f0b5; }
    .k-dim { color: #2a8a45; }

    .term-input-line { display: flex; align-items: baseline; gap: 0.5rem; }
    .term-prompt { color: #33ff66; white-space: pre; }
    .term-input {
      flex: 1;
      background: transparent;
      border: none;
      outline: none;
      color: #33ff66;
      font: inherit;
      text-shadow: inherit;
      caret-color: #33ff66;
      padding: 0;
    }
    .term-screen::-webkit-scrollbar { width: 10px; }
    .term-screen::-webkit-scrollbar-thumb { background: #1d4a2a; border-radius: 6px; }
    .term-screen::-webkit-scrollbar-track { background: transparent; }

    /* ---- Themes ---------------------------------------------------- */

    /* matrix = same as default (keep for explicit switch) */
    .term-shell.theme-matrix .term-screen,
    .term-shell.theme-default .term-screen { background: #000; color: #33ff66; text-shadow: 0 0 6px rgba(51,255,102,0.25); }

    /* solarized-dark */
    .term-shell.theme-solarized { background: #002b36; }
    .term-shell.theme-solarized .term-chrome { background: linear-gradient(#073642, #002b36); border-bottom-color: #001f27; }
    .term-shell.theme-solarized .term-title { color: #93a1a1; }
    .term-shell.theme-solarized .term-screen { background: #002b36; color: #93a1a1; text-shadow: none; }
    .term-shell.theme-solarized .k-out { color: #93a1a1; }
    .term-shell.theme-solarized .k-err { color: #dc322f; }
    .term-shell.theme-solarized .k-cmd { color: #eee8d5; }
    .term-shell.theme-solarized .k-info { color: #268bd2; }
    .term-shell.theme-solarized .k-dim { color: #586e75; }
    .term-shell.theme-solarized .term-prompt { color: #b58900; }
    .term-shell.theme-solarized .term-input { color: #eee8d5; caret-color: #eee8d5; }
    .term-shell.theme-solarized .term-screen::-webkit-scrollbar-thumb { background: #073642; }

    /* paper (light) */
    .term-shell.theme-paper { background: #fdf6e3; box-shadow: 0 10px 40px rgba(0,0,0,0.15), 0 0 0 1px #d9d2bf; }
    .term-shell.theme-paper .term-chrome { background: linear-gradient(#ece5ce, #e0d9bf); border-bottom-color: #c9c2a8; }
    .term-shell.theme-paper .term-title { color: #555; }
    .term-shell.theme-paper .term-screen { background: #fdf6e3; color: #3a3a3a; text-shadow: none; }
    .term-shell.theme-paper .k-out { color: #3a3a3a; }
    .term-shell.theme-paper .k-err { color: #b00020; }
    .term-shell.theme-paper .k-cmd { color: #111; font-weight: 600; }
    .term-shell.theme-paper .k-info { color: #1565c0; }
    .term-shell.theme-paper .k-dim { color: #8a8a8a; }
    .term-shell.theme-paper .term-prompt { color: #1565c0; }
    .term-shell.theme-paper .term-input { color: #111; caret-color: #111; }
    .term-shell.theme-paper .term-screen::-webkit-scrollbar-thumb { background: #c9c2a8; }
  `]
})
export class TerminalComponent implements OnInit, AfterViewChecked {
  lines: Line[] = [];
  input = '';
  history: string[] = [];
  private historyIndex = -1; // -1 means "current input, not navigating"
  private pendingInput = '';
  private scrollPending = false;

  username = '';
  isAdmin = false;
  exited = false;

  // UI theme: default | matrix | solarized | paper
  theme: 'default' | 'matrix' | 'solarized' | 'paper' = 'default';

  // User-defined aliases (session-scoped, persisted via localStorage)
  private aliases: Record<string, string> = {};

  @ViewChild('screen') screenRef!: ElementRef<HTMLDivElement>;
  @ViewChild('inputEl') inputRef!: ElementRef<HTMLInputElement>;

  private commands: Record<string, CommandSpec> = {};

  constructor(
    private api: ApiService,
    private auth: AuthService,
    private router: Router
  ) {}

  async ngOnInit(): Promise<void> {
    await this.auth.init();
    this.username = this.auth.getUserName() || 'guest';
    this.isAdmin = this.auth.isAdmin();

    this.loadPrefs();
    this.registerCommands();
    this.printBanner();
  }

  // ---- preferences (theme, aliases) persisted in localStorage --------

  private loadPrefs(): void {
    try {
      const t = localStorage.getItem('pakistan.theme');
      if (t === 'default' || t === 'matrix' || t === 'solarized' || t === 'paper') {
        this.theme = t;
      }
      const a = localStorage.getItem('pakistan.aliases');
      if (a) this.aliases = JSON.parse(a) || {};
    } catch { /* ignore storage errors */ }
  }

  private savePrefs(): void {
    try {
      localStorage.setItem('pakistan.theme', this.theme);
      localStorage.setItem('pakistan.aliases', JSON.stringify(this.aliases));
    } catch { /* ignore */ }
  }

  ngAfterViewChecked(): void {
    if (this.scrollPending && this.screenRef) {
      const el = this.screenRef.nativeElement;
      el.scrollTop = el.scrollHeight;
      this.scrollPending = false;
    }
  }

  prompt(): string {
    const user = this.username || 'guest';
    const badge = this.isAdmin ? '#' : '$';
    return `${user}@ssh-key-store:~${badge} `;
  }

  focusInput(): void {
    if (!this.exited) {
      this.inputRef?.nativeElement.focus();
    }
  }

  @HostListener('document:keydown', ['$event'])
  onDocKey(ev: KeyboardEvent): void {
    // Ctrl+L — clear, works even without input focus.
    if (ev.ctrlKey && (ev.key === 'l' || ev.key === 'L')) {
      ev.preventDefault();
      this.cmdClear();
    }
  }

  // ---- banner / help --------------------------------------------------

  private printBanner(): void {
    const w = (s: string) => this.println(s, 'info');
    const d = (s: string) => this.println(s, 'dim');
    w('╔════════════════════════════════════════════════════════╗');
    w('║       Pakistan Terminal — ssh-key-store shell          ║');
    w('╚════════════════════════════════════════════════════════╝');
    this.println('');
    this.println(`Logged in as: ${this.username}${this.isAdmin ? '  (admin)' : ''}`, 'out');
    d('Hints: type `help` for commands, `help <cmd>` for details.');
    d('       ↑/↓ — history,  Tab — complete,  Ctrl+L — clear screen,  `exit` — leave.');
    this.println('');
    this.println('Quick start:', 'info');
    this.println('  contours              list available contours');
    this.println('  keys production       list keys in a contour');
    this.println('  whoami                show current identity');
    this.println('  help add-key          how to add a key');
    this.println('');
  }

  private registerCommands(): void {
    const reg = (c: CommandSpec) => { this.commands[c.name] = c; };

    reg({
      name: 'help',
      usage: 'help [command]',
      summary: 'Show the list of commands, or details for one.',
      details:
        'Without arguments prints all commands with a short description.\n' +
        'With a command name prints its usage and a longer explanation.',
      run: (argv) => this.cmdHelp(argv)
    });

    reg({
      name: 'whoami',
      usage: 'whoami',
      summary: 'Print your identity and role.',
      run: () => {
        this.println(`user:  ${this.username}`);
        this.println(`role:  ${this.isAdmin ? 'admin (ssh-admin)' : 'user'}`);
        const id = this.auth.getUserId();
        if (id) this.println(`sub:   ${id}`, 'dim');
      }
    });

    reg({
      name: 'contours',
      usage: 'contours',
      summary: 'List active contours (name + id).',
      run: () => this.cmdContours()
    });

    reg({
      name: 'keys',
      usage: 'keys <contour> [--mine]',
      summary: 'List keys in a contour. Admins see all users; add --mine for yours only.',
      details:
        'Admin: by default shows all keys in the contour (username, name, fingerprint).\n' +
        'User:  always shows only your own keys in that contour.\n' +
        'Use --mine to force user-scoped listing even as admin.',
      run: (argv) => this.cmdKeys(argv)
    });

    reg({
      name: 'add-key',
      usage: 'add-key <contour> [--name <label>] <public-key...>',
      summary: 'Add a public SSH key to a contour (current user).',
      details:
        'The public key must be in authorized_keys format (ssh-rsa / ssh-ed25519 / ecdsa-*).\n' +
        'If the key contains spaces, quote the whole value or just paste it — the rest of\n' +
        'the line after known flags is treated as the key.\n\n' +
        'Examples:\n' +
        '  add-key production --name laptop ssh-ed25519 AAAA... me@host\n' +
        '  add-key dev ecdsa-sha2-nistp256 AAAA... staging@mac',
      run: (argv) => this.cmdAddKey(argv)
    });

    reg({
      name: 'rm-key',
      usage: 'rm-key <contour> <key-id>',
      summary: 'Delete a key by its UUID from a contour.',
      details:
        'You can delete your own keys. Admins can delete any key.\n' +
        'Use `keys <contour>` to see UUIDs.',
      run: (argv) => this.cmdRmKey(argv)
    });

    reg({
      name: 'cat-key',
      usage: 'cat-key <contour> <key-id>',
      summary: 'Print the full public key value for a given key id.',
      run: (argv) => this.cmdCatKey(argv)
    });

    reg({
      name: 'user-keys',
      usage: 'user-keys <username> [contour]',
      summary: 'List all keys of a user across contours (full public key included).',
      details:
        'Looks up every key owned by <username> and groups them by contour.\n' +
        'The full public key is printed so you can copy-paste it directly.\n' +
        'Pass an optional contour (name or UUID) to restrict to a single contour.',
      run: (argv) => this.cmdUserKeys(argv)
    });

    reg({
      name: 'export',
      usage: 'export <contour> [--format json|authorized_keys]',
      summary: 'Export all keys of a contour. Default: authorized_keys.',
      run: (argv) => this.cmdExport(argv)
    });

    reg({
      name: 'find-key',
      usage: 'find-key <fingerprint|substring>',
      summary: 'Search for keys by fingerprint, id, public key or name substring.',
      details:
        'As admin the search scans all keys of all contours.\n' +
        'As a regular user the search is limited to your own keys.\n' +
        'The match is case-insensitive against: fingerprint, id, public_key, name.',
      run: (argv) => this.cmdFindKey(argv)
    });

    reg({
      name: 'users',
      usage: 'users [contour]',
      summary: 'List unique usernames (globally or within a contour) with key counts.',
      details:
        'Without a contour: iterates all contours, aggregates unique usernames.\n' +
        'With a contour: lists usernames and their key count in that contour.\n' +
        'Requires admin role (uses the full contour key export).',
      adminOnly: true,
      run: (argv) => this.cmdUsers(argv)
    });

    reg({
      name: 'grep',
      usage: 'grep <pattern> [-n N]',
      summary: 'Filter the scrollback by a regex or substring. -n limits to last N lines.',
      details:
        'Pattern is tried as a regex first (case-insensitive); on syntax error it\n' +
        'falls back to plain substring match.\n' +
        'Example: grep SHA256  |  grep "ed25519"  |  grep production -n 200',
      run: (argv) => this.cmdGrep(argv)
    });

    reg({
      name: 'copy',
      usage: 'copy <contour> <key-id>',
      summary: 'Copy the full public key to the clipboard.',
      run: (argv) => this.cmdCopy(argv)
    });

    reg({
      name: 'pbcopy',
      usage: 'pbcopy <text...>',
      summary: 'Copy arbitrary text to the clipboard (rest of the line).',
      run: (argv) => this.cmdPbcopy(argv)
    });

    reg({
      name: 'pbpaste',
      usage: 'pbpaste',
      summary: 'Paste the clipboard contents into the terminal output.',
      run: () => this.cmdPbpaste()
    });

    reg({
      name: 'contour-info',
      usage: 'contour-info <contour>',
      summary: 'Show contour details: id, description, status, totals.',
      run: (argv) => this.cmdContourInfo(argv)
    });

    reg({
      name: 'add-contour',
      usage: 'add-contour <name> [--desc <description>]',
      summary: 'Create a new contour (admin only).',
      adminOnly: true,
      run: (argv) => this.cmdAddContour(argv)
    });

    reg({
      name: 'rm-contour',
      usage: 'rm-contour <contour> [--yes]',
      summary: 'Delete a contour and all its keys (admin only).',
      details:
        'Asks for confirmation unless --yes is given.\n' +
        'The underlying DB cascade deletes every key inside the contour.',
      adminOnly: true,
      run: (argv) => this.cmdRmContour(argv)
    });

    reg({
      name: 'stats',
      usage: 'stats',
      summary: 'Show system-wide statistics (contours, keys, unique users).',
      run: () => this.cmdStats()
    });

    reg({
      name: 'open',
      usage: 'open <page>',
      summary: 'Open an Angular page: keys | contours | users | terminal | login.',
      run: (argv) => this.cmdOpen(argv)
    });

    reg({
      name: 'theme',
      usage: 'theme [name]',
      summary: 'Get or set the terminal theme: default | matrix | solarized | paper.',
      run: (argv) => this.cmdTheme(argv)
    });

    reg({
      name: 'motd',
      usage: 'motd',
      summary: 'Re-print the startup banner.',
      run: () => this.printBanner()
    });

    reg({
      name: 'alias',
      usage: 'alias [name=command] | alias list',
      summary: 'Define, list or invoke session aliases (persisted in localStorage).',
      details:
        'Examples:\n' +
        '  alias                         same as `alias list`\n' +
        '  alias k=keys                  define an alias\n' +
        '  alias prod="keys production"  quoted command with args\n' +
        '  unalias k                     remove an alias',
      run: (argv) => this.cmdAlias(argv)
    });

    reg({
      name: 'unalias',
      usage: 'unalias <name>',
      summary: 'Remove a previously defined alias.',
      run: (argv) => this.cmdUnalias(argv)
    });

    reg({
      name: 'clear',
      usage: 'clear',
      summary: 'Clear the screen (Ctrl+L).',
      run: () => this.cmdClear()
    });

    reg({
      name: 'history',
      usage: 'history',
      summary: 'Show the command history for this session.',
      run: () => {
        if (!this.history.length) {
          this.println('(empty)', 'dim');
          return;
        }
        this.history.forEach((h, i) => this.println(`${String(i + 1).padStart(4)}  ${h}`));
      }
    });

    reg({
      name: 'echo',
      usage: 'echo [args...]',
      summary: 'Print arguments separated by spaces.',
      run: (argv) => this.println(argv.slice(1).join(' '))
    });

    reg({
      name: 'date',
      usage: 'date',
      summary: 'Print the current local date/time.',
      run: () => this.println(new Date().toString())
    });

    reg({
      name: 'exit',
      usage: 'exit',
      summary: 'End the terminal session (refresh the page to restart).',
      run: () => {
        this.println('Session closed. Reload the page to start a new one.', 'info');
        this.exited = true;
      }
    });
  }

  // ---- input / history / completion ------------------------------------

  onEnter(): void {
    if (this.exited) return;
    const raw = this.input;
    this.input = '';
    this.historyIndex = -1;

    const line = raw.trim();
    this.println(this.prompt() + raw, 'cmd');

    if (!line) return;

    // Push to history, de-duplicating consecutive identical entries.
    if (this.history[this.history.length - 1] !== line) {
      this.history.push(line);
    }

    void this.execute(line);
  }

  onArrow(delta: number, ev: Event): void {
    ev.preventDefault();
    if (!this.history.length) return;

    if (this.historyIndex === -1) {
      this.pendingInput = this.input;
      this.historyIndex = this.history.length;
    }
    this.historyIndex = Math.max(0, Math.min(this.history.length, this.historyIndex + delta));

    this.input = this.historyIndex === this.history.length
      ? this.pendingInput
      : this.history[this.historyIndex];
  }

  onTab(ev: Event): void {
    ev.preventDefault();
    const parts = this.input.split(/\s+/);
    if (parts.length !== 1) return; // only complete the command itself

    const prefix = parts[0];
    const pool = [...Object.keys(this.commands), ...Object.keys(this.aliases)];
    const matches = Array.from(new Set(pool)).filter(c => c.startsWith(prefix)).sort();
    if (matches.length === 1) {
      this.input = matches[0] + ' ';
    } else if (matches.length > 1) {
      this.println(this.prompt() + this.input, 'cmd');
      this.println(matches.join('  '), 'dim');
    }
  }

  // ---- dispatcher ------------------------------------------------------

  private async execute(line: string, depth: number = 0): Promise<void> {
    if (depth > 8) {
      this.println('alias: recursion limit reached', 'err');
      return;
    }
    const argv = this.tokenize(line);
    const name = argv[0];

    // Alias expansion: first token is replaced by its definition + remaining args.
    if (name && this.aliases[name]) {
      const expanded = this.aliases[name] + (argv.length > 1 ? ' ' + argv.slice(1).join(' ') : '');
      await this.execute(expanded, depth + 1);
      return;
    }

    const cmd = this.commands[name];
    if (!cmd) {
      this.println(`${name}: command not found. Type 'help' for the list.`, 'err');
      return;
    }
    try {
      await cmd.run(argv);
    } catch (err) {
      this.println(`error: ${extractErrorMessage(err)}`, 'err');
    }
  }

  // Simple POSIX-ish tokenizer: supports quoted segments ("..." and '...').
  // Keeps unquoted tokens as-is. Enough for our use cases without pulling a
  // parser dependency.
  private tokenize(s: string): string[] {
    const out: string[] = [];
    let buf = '';
    let i = 0;
    let quote: '"' | "'" | null = null;
    while (i < s.length) {
      const ch = s[i];
      if (quote) {
        if (ch === quote) { quote = null; i++; continue; }
        buf += ch; i++; continue;
      }
      if (ch === '"' || ch === "'") { quote = ch as any; i++; continue; }
      if (/\s/.test(ch)) {
        if (buf) { out.push(buf); buf = ''; }
        i++; continue;
      }
      buf += ch; i++;
    }
    if (buf) out.push(buf);
    return out;
  }

  // ---- commands --------------------------------------------------------

  private cmdHelp(argv: string[]): void {
    if (argv.length >= 2) {
      const cmd = this.commands[argv[1]];
      if (!cmd) {
        this.println(`help: no such command: ${argv[1]}`, 'err');
        return;
      }
      this.println(`  ${cmd.usage}`, 'info');
      this.println(`  ${cmd.summary}`);
      if (cmd.details) {
        this.println('');
        cmd.details.split('\n').forEach(ln => this.println('  ' + ln, 'dim'));
      }
      return;
    }
    this.println('Available commands:', 'info');
    const names = Object.keys(this.commands).sort();
    const maxLen = Math.max(...names.map(n => n.length));
    for (const n of names) {
      const c = this.commands[n];
      this.println(`  ${n.padEnd(maxLen + 2)} ${c.summary}`);
    }
    this.println('');
    this.println('Type `help <command>` for details.', 'dim');
  }

  private async cmdContours(): Promise<void> {
    const req = this.isAdmin ? this.api.getContoursAdmin() : this.api.getContours();
    const res: any = await firstValueFrom(req);
    const contours: Contour[] = res?.contours || [];
    if (!contours.length) { this.println('(no contours)', 'dim'); return; }
    const nameLen = Math.max(4, ...contours.map(c => c.name.length));
    this.println(`${'NAME'.padEnd(nameLen)}  ID`, 'info');
    for (const c of contours) {
      const marker = (c as any).is_active === false ? ' (inactive)' : '';
      this.println(`${c.name.padEnd(nameLen)}  ${c.id}${marker}`);
    }
  }

  private async resolveContour(name: string): Promise<Contour> {
    const req = this.isAdmin ? this.api.getContoursAdmin() : this.api.getContours();
    const res: any = await firstValueFrom(req);
    const contours: Contour[] = res?.contours || [];
    const hit = contours.find(c => c.name.toLowerCase() === name.toLowerCase() || c.id === name);
    if (!hit) {
      throw new Error(`contour "${name}" not found (available: ${contours.map(c => c.name).join(', ') || 'none'})`);
    }
    return hit;
  }

  private async cmdKeys(argv: string[]): Promise<void> {
    if (argv.length < 2) {
      this.println('usage: keys <contour> [--mine]', 'err');
      return;
    }
    const flags = new Set(argv.slice(2));
    const mine = flags.has('--mine');
    const contour = await this.resolveContour(argv[1]);

    const req = (this.isAdmin && !mine)
      ? this.api.getContourKeys(contour.id)
      : this.api.getMyKeys(contour.id);
    const res: any = await firstValueFrom(req);
    const keys: Key[] = res?.keys || [];

    if (!keys.length) { this.println(`(no keys in ${contour.name})`, 'dim'); return; }

    const uLen = Math.max(8, ...keys.map(k => (k.username || '').length));
    const nLen = Math.max(4, ...keys.map(k => (k.name || '').length));
    this.println(
      `${'USERNAME'.padEnd(uLen)}  ${'NAME'.padEnd(nLen)}  FINGERPRINT                                         ID`,
      'info'
    );
    for (const k of keys) {
      const name = k.name || '-';
      const user = k.username || '-';
      this.println(`${user.padEnd(uLen)}  ${name.padEnd(nLen)}  ${k.fingerprint.padEnd(50)}  ${k.id}`);
    }
    this.println('');
    this.println(`${keys.length} key(s) in contour ${contour.name}`, 'dim');
  }

  private async cmdAddKey(argv: string[]): Promise<void> {
    if (argv.length < 3) {
      this.println('usage: add-key <contour> [--name <label>] <public-key...>', 'err');
      return;
    }
    const contour = await this.resolveContour(argv[1]);

    // Consume [--name <label>] in any order after the contour.
    const rest = argv.slice(2);
    let keyName = '';
    const keyParts: string[] = [];
    for (let i = 0; i < rest.length; i++) {
      const tok = rest[i];
      if ((tok === '--name' || tok === '-n') && i + 1 < rest.length) {
        keyName = rest[i + 1];
        i++;
        continue;
      }
      keyParts.push(tok);
    }
    const publicKey = keyParts.join(' ').trim();
    if (!publicKey) {
      this.println('error: public key is required', 'err');
      return;
    }

    const res: any = await firstValueFrom(this.api.addKey(contour.id, publicKey, keyName));
    this.println(`added key ${res?.id}`, 'info');
    if (res?.fingerprint) this.println(`fingerprint: ${res.fingerprint}`, 'dim');
  }

  private async cmdRmKey(argv: string[]): Promise<void> {
    if (argv.length < 3) {
      this.println('usage: rm-key <contour> <key-id>', 'err');
      return;
    }
    const contour = await this.resolveContour(argv[1]);
    const keyId = argv[2];
    await firstValueFrom(this.api.deleteKey(contour.id, keyId));
    this.println(`deleted key ${keyId}`, 'info');
  }

  private async cmdCatKey(argv: string[]): Promise<void> {
    if (argv.length < 3) {
      this.println('usage: cat-key <contour> <key-id>', 'err');
      return;
    }
    const contour = await this.resolveContour(argv[1]);
    const keyId = argv[2];

    // Prefer the admin-capable endpoint; fall back to /my/keys.
    const req = this.isAdmin
      ? this.api.getContourKeys(contour.id)
      : this.api.getMyKeys(contour.id);
    const res: any = await firstValueFrom(req);
    const keys: Key[] = res?.keys || [];
    const hit = keys.find(k => k.id === keyId);
    if (!hit) {
      this.println(`key ${keyId} not found in ${contour.name}`, 'err');
      return;
    }
    this.println(hit.public_key);
  }

  private async cmdUserKeys(argv: string[]): Promise<void> {
    if (argv.length < 2) {
      this.println('usage: user-keys <username> [contour]', 'err');
      return;
    }
    const username = argv[1];
    let contourId: string | undefined;
    if (argv.length >= 3) {
      const contour = await this.resolveContour(argv[2]);
      contourId = contour.id;
    }

    const res = await firstValueFrom(this.api.getKeysByUsername(username, contourId));
    if (!res || !res.total_keys) {
      this.println(`(no keys found for ${username})`, 'dim');
      return;
    }

    this.println(`user:  ${res.username}`, 'info');
    this.println(`total: ${res.total_keys} key(s) across ${res.contours.length} contour(s)`, 'dim');
    this.println('');

    for (const group of res.contours) {
      const header = group.contour_name
        ? `── ${group.contour_name}  (${group.contour_id})`
        : `── ${group.contour_id}`;
      this.println(header, 'info');
      for (const k of group.keys) {
        const label = k.name ? `${k.name}  ` : '';
        this.println(`  ${label}[${k.fingerprint}]  id=${k.id}`, 'dim');
        this.println(`  ${k.public_key}`);
        this.println('');
      }
    }
  }

  private async cmdExport(argv: string[]): Promise<void> {
    if (argv.length < 2) {
      this.println('usage: export <contour> [--format json|authorized_keys]', 'err');
      return;
    }
    const contour = await this.resolveContour(argv[1]);
    let format = 'authorized_keys';
    for (let i = 2; i < argv.length; i++) {
      if (argv[i] === '--format' && i + 1 < argv.length) { format = argv[i + 1]; i++; }
    }

    if (format === 'json') {
      const res: any = await firstValueFrom(this.api.getContourKeys(contour.id));
      this.println(JSON.stringify(res, null, 2));
      return;
    }
    if (format === 'authorized_keys') {
      const text = await firstValueFrom(this.api.getContourKeysAsText(contour.id));
      const trimmed = (text || '').replace(/\n+$/, '');
      if (!trimmed) { this.println(`(no keys in ${contour.name})`, 'dim'); return; }
      trimmed.split('\n').forEach(ln => this.println(ln));
      return;
    }
    this.println(`unknown format: ${format} (expected json|authorized_keys)`, 'err');
  }

  private cmdClear(): void {
    this.lines = [];
  }

  // ---- new commands ----------------------------------------------------

  private async cmdFindKey(argv: string[]): Promise<void> {
    if (argv.length < 2) {
      this.println('usage: find-key <fingerprint|substring>', 'err');
      return;
    }
    const needle = argv.slice(1).join(' ').toLowerCase();

    // Build a list of (contour, keys) across all contours we can read.
    const contoursRes: any = await firstValueFrom(
      this.isAdmin ? this.api.getContoursAdmin() : this.api.getContours()
    );
    const contours: Contour[] = contoursRes?.contours || [];

    type Row = { contour: string; key: Key };
    const rows: Row[] = [];
    for (const c of contours) {
      try {
        const req = this.isAdmin ? this.api.getContourKeys(c.id) : this.api.getMyKeys(c.id);
        const r: any = await firstValueFrom(req);
        for (const k of (r?.keys || []) as Key[]) {
          const hay = `${k.fingerprint} ${k.id} ${k.public_key} ${k.name || ''}`.toLowerCase();
          if (hay.includes(needle)) rows.push({ contour: c.name, key: k });
        }
      } catch { /* skip contour we cannot read */ }
    }

    if (!rows.length) { this.println(`(no keys matching "${argv.slice(1).join(' ')}")`, 'dim'); return; }

    const cLen = Math.max(7, ...rows.map(r => r.contour.length));
    const uLen = Math.max(8, ...rows.map(r => (r.key.username || '').length));
    this.println(
      `${'CONTOUR'.padEnd(cLen)}  ${'USERNAME'.padEnd(uLen)}  FINGERPRINT                                         ID`,
      'info'
    );
    for (const r of rows) {
      this.println(
        `${r.contour.padEnd(cLen)}  ${(r.key.username || '-').padEnd(uLen)}  ${r.key.fingerprint.padEnd(50)}  ${r.key.id}`
      );
    }
    this.println('');
    this.println(`${rows.length} match(es)`, 'dim');
  }

  private async cmdUsers(argv: string[]): Promise<void> {
    if (!this.isAdmin) {
      this.println('users: admin role required (needs /contours/:id/keys full listing)', 'err');
      return;
    }

    if (argv.length >= 2) {
      // Users in a single contour
      const contour = await this.resolveContour(argv[1]);
      const r: any = await firstValueFrom(this.api.getContourKeys(contour.id));
      const keys: Key[] = r?.keys || [];
      if (!keys.length) { this.println(`(no users in ${contour.name})`, 'dim'); return; }
      const counts = new Map<string, number>();
      for (const k of keys) counts.set(k.username || '-', (counts.get(k.username || '-') || 0) + 1);
      const sorted = [...counts.entries()].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
      const uLen = Math.max(8, ...sorted.map(e => e[0].length));
      this.println(`${'USERNAME'.padEnd(uLen)}  KEYS`, 'info');
      for (const [u, n] of sorted) this.println(`${u.padEnd(uLen)}  ${n}`);
      this.println('');
      this.println(`${sorted.length} user(s) in ${contour.name}`, 'dim');
      return;
    }

    // Global: iterate all contours
    const cr: any = await firstValueFrom(this.api.getContoursAdmin());
    const contours: Contour[] = cr?.contours || [];
    const counts = new Map<string, number>();
    for (const c of contours) {
      try {
        const r: any = await firstValueFrom(this.api.getContourKeys(c.id));
        for (const k of (r?.keys || []) as Key[]) {
          counts.set(k.username || '-', (counts.get(k.username || '-') || 0) + 1);
        }
      } catch { /* skip */ }
    }
    if (!counts.size) { this.println('(no users)', 'dim'); return; }
    const sorted = [...counts.entries()].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
    const uLen = Math.max(8, ...sorted.map(e => e[0].length));
    this.println(`${'USERNAME'.padEnd(uLen)}  KEYS`, 'info');
    for (const [u, n] of sorted) this.println(`${u.padEnd(uLen)}  ${n}`);
    this.println('');
    this.println(`${sorted.length} unique user(s) across ${contours.length} contour(s)`, 'dim');
  }

  private cmdGrep(argv: string[]): void {
    if (argv.length < 2) {
      this.println('usage: grep <pattern> [-n N]', 'err');
      return;
    }
    let limit = 0;
    const patternParts: string[] = [];
    for (let i = 1; i < argv.length; i++) {
      if (argv[i] === '-n' && i + 1 < argv.length) {
        const n = parseInt(argv[i + 1], 10);
        if (!isNaN(n) && n > 0) limit = n;
        i++;
        continue;
      }
      patternParts.push(argv[i]);
    }
    const pattern = patternParts.join(' ');
    if (!pattern) { this.println('grep: empty pattern', 'err'); return; }

    let re: RegExp | null = null;
    try { re = new RegExp(pattern, 'i'); } catch { re = null; }
    const needle = pattern.toLowerCase();

    const haystack = limit > 0 ? this.lines.slice(-limit) : this.lines.slice();
    const matches = haystack.filter(ln =>
      re ? re.test(ln.text) : ln.text.toLowerCase().includes(needle)
    );

    if (!matches.length) { this.println('(no matches)', 'dim'); return; }
    for (const ln of matches) this.println(ln.text, 'out');
    this.println('');
    this.println(`${matches.length} match(es)`, 'dim');
  }

  private async cmdCopy(argv: string[]): Promise<void> {
    if (argv.length < 3) {
      this.println('usage: copy <contour> <key-id>', 'err');
      return;
    }
    const contour = await this.resolveContour(argv[1]);
    const keyId = argv[2];
    const req = this.isAdmin ? this.api.getContourKeys(contour.id) : this.api.getMyKeys(contour.id);
    const res: any = await firstValueFrom(req);
    const hit = (res?.keys as Key[] | undefined)?.find(k => k.id === keyId);
    if (!hit) { this.println(`key ${keyId} not found in ${contour.name}`, 'err'); return; }

    const ok = await this.writeClipboard(hit.public_key);
    if (ok) this.println(`copied public key (${hit.fingerprint}) to clipboard`, 'info');
    else this.println('clipboard write failed (browser blocked it?)', 'err');
  }

  private async cmdPbcopy(argv: string[]): Promise<void> {
    const text = argv.slice(1).join(' ');
    if (!text) { this.println('usage: pbcopy <text...>', 'err'); return; }
    const ok = await this.writeClipboard(text);
    this.println(ok ? `copied ${text.length} char(s)` : 'clipboard write failed', ok ? 'info' : 'err');
  }

  private async cmdPbpaste(): Promise<void> {
    try {
      if (!navigator.clipboard?.readText) {
        this.println('pbpaste: clipboard read not supported in this browser', 'err');
        return;
      }
      const text = await navigator.clipboard.readText();
      if (!text) { this.println('(clipboard empty)', 'dim'); return; }
      text.split('\n').forEach(ln => this.println(ln));
    } catch (e: any) {
      this.println(`pbpaste: ${e?.message || 'read failed (permission denied?)'}`, 'err');
    }
  }

  private async cmdContourInfo(argv: string[]): Promise<void> {
    if (argv.length < 2) { this.println('usage: contour-info <contour>', 'err'); return; }
    const contour = await this.resolveContour(argv[1]);

    this.println(`name:        ${contour.name}`, 'info');
    this.println(`id:          ${contour.id}`);
    if ((contour as any).description) this.println(`description: ${(contour as any).description}`);
    this.println(`active:      ${(contour as any).is_active !== false ? 'yes' : 'no'}`);
    if ((contour as any).created_by) this.println(`created by:  ${(contour as any).created_by}`, 'dim');
    if ((contour as any).created_at) this.println(`created at:  ${(contour as any).created_at}`, 'dim');

    // Totals — admins get everyone, users get their own.
    try {
      const req = this.isAdmin ? this.api.getContourKeys(contour.id) : this.api.getMyKeys(contour.id);
      const r: any = await firstValueFrom(req);
      const keys: Key[] = r?.keys || [];
      const users = new Set(keys.map(k => k.username || '-'));
      this.println('');
      this.println(`total keys:  ${keys.length}${this.isAdmin ? '' : '  (your keys)'}`);
      if (this.isAdmin) this.println(`unique users: ${users.size}`);
    } catch (e: any) {
      this.println(`(could not load keys: ${extractErrorMessage(e)})`, 'dim');
    }
  }

  private async cmdAddContour(argv: string[]): Promise<void> {
    if (!this.isAdmin) { this.println('add-contour: admin role required', 'err'); return; }
    if (argv.length < 2) { this.println('usage: add-contour <name> [--desc <description>]', 'err'); return; }

    const name = argv[1];
    let description = '';
    for (let i = 2; i < argv.length; i++) {
      if ((argv[i] === '--desc' || argv[i] === '-d') && i + 1 < argv.length) {
        description = argv[i + 1];
        i++;
      }
    }
    const res: any = await firstValueFrom(this.api.createContour(name, description));
    this.println(`created contour "${name}"`, 'info');
    if (res?.id) this.println(`id: ${res.id}`, 'dim');
  }

  private async cmdRmContour(argv: string[]): Promise<void> {
    if (!this.isAdmin) { this.println('rm-contour: admin role required', 'err'); return; }
    if (argv.length < 2) { this.println('usage: rm-contour <contour> [--yes]', 'err'); return; }

    const contour = await this.resolveContour(argv[1]);
    const yes = argv.includes('--yes') || argv.includes('-y');
    if (!yes) {
      const ok = typeof confirm === 'function'
        ? confirm(`Delete contour "${contour.name}" and ALL its keys? This cannot be undone.`)
        : false;
      if (!ok) { this.println('cancelled', 'dim'); return; }
    }
    await firstValueFrom(this.api.deleteContour(contour.id));
    this.println(`deleted contour "${contour.name}"`, 'info');
  }

  private async cmdStats(): Promise<void> {
    const cr: any = await firstValueFrom(
      this.isAdmin ? this.api.getContoursAdmin() : this.api.getContours()
    );
    const contours: Contour[] = cr?.contours || [];
    let totalKeys = 0;
    const users = new Map<string, number>();
    const perContour: Array<{ name: string; keys: number }> = [];

    for (const c of contours) {
      try {
        const req = this.isAdmin ? this.api.getContourKeys(c.id) : this.api.getMyKeys(c.id);
        const r: any = await firstValueFrom(req);
        const keys: Key[] = r?.keys || [];
        totalKeys += keys.length;
        perContour.push({ name: c.name, keys: keys.length });
        for (const k of keys) users.set(k.username || '-', (users.get(k.username || '-') || 0) + 1);
      } catch { perContour.push({ name: c.name, keys: 0 }); }
    }

    this.println('── system stats ─────────────────────────────────', 'info');
    this.println(`contours:      ${contours.length}`);
    this.println(`keys:          ${totalKeys}${this.isAdmin ? '' : '  (your keys)'}`);
    if (this.isAdmin) this.println(`unique users:  ${users.size}`);
    this.println('');

    this.println('top contours by key count:', 'info');
    perContour.sort((a, b) => b.keys - a.keys);
    for (const c of perContour.slice(0, 5)) {
      this.println(`  ${c.name.padEnd(20)} ${c.keys}`);
    }

    if (this.isAdmin && users.size) {
      this.println('');
      this.println('top users:', 'info');
      const top = [...users.entries()].sort((a, b) => b[1] - a[1]).slice(0, 5);
      for (const [u, n] of top) this.println(`  ${u.padEnd(20)} ${n}`);
    }
  }

  private cmdOpen(argv: string[]): void {
    if (argv.length < 2) {
      this.println('usage: open <page>   (keys|contours|users|terminal|login)', 'err');
      return;
    }
    const page = argv[1].toLowerCase();
    const allowed = ['keys', 'contours', 'users', 'terminal', 'login'];
    if (!allowed.includes(page)) {
      this.println(`open: unknown page "${page}". Allowed: ${allowed.join(', ')}`, 'err');
      return;
    }
    this.router.navigate(['/' + page]);
    this.println(`→ navigating to /${page}`, 'info');
  }

  private cmdTheme(argv: string[]): void {
    const names: Array<typeof this.theme> = ['default', 'matrix', 'solarized', 'paper'];
    if (argv.length < 2) {
      this.println(`current theme: ${this.theme}`, 'info');
      this.println(`available: ${names.join(', ')}`, 'dim');
      return;
    }
    const want = argv[1].toLowerCase() as typeof this.theme;
    if (!names.includes(want)) {
      this.println(`theme: unknown "${argv[1]}". Allowed: ${names.join(', ')}`, 'err');
      return;
    }
    this.theme = want;
    this.savePrefs();
    this.println(`theme set to ${want}`, 'info');
  }

  private cmdAlias(argv: string[]): void {
    // `alias` or `alias list` -> list
    if (argv.length < 2 || (argv.length === 2 && argv[1] === 'list')) {
      const names = Object.keys(this.aliases).sort();
      if (!names.length) { this.println('(no aliases)', 'dim'); return; }
      const w = Math.max(...names.map(n => n.length));
      for (const n of names) this.println(`${n.padEnd(w)}  =  ${this.aliases[n]}`);
      return;
    }

    // `alias name=cmd with args`
    const joined = argv.slice(1).join(' ');
    const eq = joined.indexOf('=');
    if (eq <= 0) {
      this.println('usage: alias name=<command>    (or: alias list)', 'err');
      return;
    }
    const name = joined.slice(0, eq).trim();
    let value = joined.slice(eq + 1).trim();
    // strip surrounding quotes if present
    if ((value.startsWith('"') && value.endsWith('"')) || (value.startsWith("'") && value.endsWith("'"))) {
      value = value.slice(1, -1);
    }
    if (!name || !value) { this.println('alias: name and command required', 'err'); return; }
    if (this.commands[name]) {
      this.println(`alias: refusing to shadow built-in command "${name}"`, 'err');
      return;
    }
    this.aliases[name] = value;
    this.savePrefs();
    this.println(`alias set: ${name} = ${value}`, 'info');
  }

  private cmdUnalias(argv: string[]): void {
    if (argv.length < 2) { this.println('usage: unalias <name>', 'err'); return; }
    const name = argv[1];
    if (!(name in this.aliases)) { this.println(`unalias: no such alias "${name}"`, 'err'); return; }
    delete this.aliases[name];
    this.savePrefs();
    this.println(`removed alias "${name}"`, 'info');
  }

  // ---- clipboard helper -----------------------------------------------

  private async writeClipboard(text: string): Promise<boolean> {
    try {
      if (navigator.clipboard && (window as any).isSecureContext) {
        await navigator.clipboard.writeText(text);
        return true;
      }
    } catch { /* fallthrough */ }
    try {
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      const ok = document.execCommand('copy');
      document.body.removeChild(ta);
      return ok;
    } catch {
      return false;
    }
  }

  // ---- output helpers --------------------------------------------------

  private println(text: string, kind: LineKind = 'out'): void {
    this.lines.push({ kind, text });
    this.scrollPending = true;
  }
}
