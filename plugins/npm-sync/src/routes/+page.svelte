
<script lang="ts">
  import * as Alert from "@getarcaneapp/ui/alert";
  import { ArcaneButton, ButtonTooltip } from "@getarcaneapp/ui/arcane-button";
  import { SearchIcon } from "@getarcaneapp/ui/icons";
  import { Input } from "@getarcaneapp/ui/input";
  import * as InputGroup from "@getarcaneapp/ui/input-group";
  import { Label } from "@getarcaneapp/ui/label";
  import * as Select from "@getarcaneapp/ui/select";
  import { Switch } from "@getarcaneapp/ui/switch";
  import * as Table from "@getarcaneapp/ui/table";
  import * as Tooltip from "@getarcaneapp/ui/tooltip";
  import { onMount } from "svelte";
  import SettingsIcon from "virtual:icons/solar/settings-bold";

  import type {
    ApplyResult,
    ContainerRow,
    DomainCheck,
    EditForm,
    Editing,
    Environment,
    Form,
    Reply,
    State,
    Status,
  } from "../lib/types";
  import { i18n, observeLanguage, t } from "../lib/i18n.svelte";

  import "../app.css";

  type RowWithEnvironment = ContainerRow & { environment: Environment };

  const section = "divide-y divide-border/50 overflow-hidden rounded-xl border border-border/70 bg-card/10 *:px-5 *:py-4";
  const row = "grid gap-x-8 gap-y-2 md:grid-cols-[minmax(0,1fr)_min(22rem,55%)] md:items-center";
  const stateDots: Record<State, string> = {
    pending: "bg-warning",
    exists: "bg-success",
    differs: "bg-warning",
    duplicate: "bg-destructive",
    invalid: "bg-destructive",
    "not-published": "bg-muted-foreground",
    "ambiguous-port": "bg-muted-foreground",
    "no-port": "bg-muted-foreground",
    "no-ip": "bg-muted-foreground",
    disabled: "bg-muted-foreground",
    secondary: "bg-muted-foreground",
    external: "bg-muted-foreground",
  };
  const states = $derived<Record<State, { label: string; dot: string }>>({
    pending: { label: t("Do utworzenia", "Would create"), dot: stateDots.pending },
    exists: { label: t("Zgodny", "Matches"), dot: stateDots.exists },
    differs: { label: t("Różni się", "Differs"), dot: stateDots.differs },
    duplicate: { label: t("Duplikat", "Duplicate"), dot: stateDots.duplicate },
    invalid: { label: t("Nieprawidłowy", "Invalid"), dot: stateDots.invalid },
    "not-published": { label: t("Port nieopublikowany", "Not published"), dot: stateDots["not-published"] },
    "ambiguous-port": { label: t("Wiele portów", "Many ports"), dot: stateDots["ambiguous-port"] },
    "no-port": { label: t("Brak portu", "No port"), dot: stateDots["no-port"] },
    "no-ip": { label: t("Brak IP", "No IP"), dot: stateDots["no-ip"] },
    disabled: { label: t("Pominięty", "Skipped"), dot: stateDots.disabled },
    secondary: { label: t("Drugorzędny serwis", "Secondary service"), dot: stateDots.secondary },
    external: { label: t("Inny host", "Other host"), dot: stateDots.external },
  });

  const stateOrder: State[] = ["pending", "exists", "differs", "duplicate", "invalid", "not-published", "ambiguous-port", "no-port", "no-ip", "disabled", "secondary", "external"];
  const hiddenStates: State[] = ["no-port", "not-published", "disabled", "secondary", "external"];
  const modes = $derived([
    { value: "host", label: t("Adres hosta + opublikowany port", "Host address + published port") },
    { value: "container", label: t("IP kontenera + port wewnętrzny", "Container IP + internal port") },
  ]);
  const schemes = ["http", "https"];
  const firstNetwork = "__first__";

  let status = $state.raw<Reply<Status>>();
  let errors = $state.raw<string[]>([]);
  let search = $state("");
  let selected = $state<State>();
  let busy = $state(false);
  let form = $state<Form>();
  let opened = $state("");
  let showAll = $state(false);
  let editing = $state.raw<Editing>();
  let editForm = $state<EditForm>();
  let openedEdit = $state("");
  let checks = $state.raw<DomainCheck[]>([]);
  let checkError = $state("");
  let checkSeq = 0;
  let notice = $state("");
  let formError = $state("");
  let deleteArmed = $state(false);

  const environments = $derived(status?.byEnvironment ?? []);
  const configured = $derived(environments.find(({ data }) => data.settings));
  const syncInfo = $derived(environments.find(({ data }) => data.sync)?.data.sync);
  const zone = $derived(configured?.data.settings?.zone ?? syncInfo?.zone ?? "");
  const problems = $derived([...new Set([
    ...errors,
    ...(status?.failedEnvironments ?? []).map(({ environment, message }) => message),
    ...environments.flatMap(({ environment, data }) => data.sync?.problem ? [data.sync.problem] : []),
  ])]);
  const rows = $derived(environments.flatMap(({ environment, data }) => (data.sync?.containers ?? []).map((item) => ({ ...item, environment }))));
  const showEnvironment = $derived(new Set(rows.map(({ environment }) => environment.id)).size > 1);
  const counts = $derived(stateOrder
    .map((state) => ({ state, count: rows.filter((item) => item.state === state).length }))
    .filter(({ state, count }) => count || state === selected));
  const matches = $derived(rows.filter((item) => {
    if (selected) {
      if (item.state !== selected) return false;
    } else if (!showAll && hiddenStates.includes(item.state)) {
      return false;
    }
    return [item.domain, item.container, item.image, item.detail, item.npmTarget ?? "", item.targetHost ?? "", item.containerIp ?? "", item.project ?? "", ...(item.aliases ?? []), item.environment.name]
      .some((value) => value.toLowerCase().includes(search.trim().toLowerCase()));
  }));
  const columns = $derived(6 + (showEnvironment ? 1 : 0));
  const editingRow = $derived(editing ? rows.find((item) => item.environment.id === editing?.environmentId && item.container === editing?.container) : undefined);
  const editHostPlaceholder = $derived(editingRow?.domain
    ? (zone && editingRow.domain.endsWith("." + zone) ? editingRow.domain.slice(0, -(zone.length + 1)) : editingRow.domain)
    : "");
  const editPortOptions = $derived(editingRow?.portOptions ?? []);

  function portOptionLabel(value: string) {
    if (value === "__auto__") return t("Auto (wykryj)", "Auto (detect)");
    if (value === "__custom__") return t("Własny port", "Custom port");
    const option = editPortOptions.find((item) => String(item.containerPort) === value);
    if (!option) return value;
    return `${option.containerPort}${option.publishedPort ? ` (host ${option.publishedPort})` : ""}`;
  }

  function explain(cause: unknown) {
    return (cause as Error)?.message || String(cause);
  }

  function fmtTime(value?: string) {
    if (!value) return t("nigdy", "never");
    const date = new Date(value);
    return isNaN(date.getTime()) ? value : date.toLocaleString();
  }

  async function readSettings(): Promise<Form> {
    const networks = new Map<string, string[]>();
    try {
      for (const { environment, data } of (await arcane.call<{ networks: string[] }>("networks", { lang: i18n.lang })).byEnvironment) {
        networks.set(environment.id, data.networks ?? []);
      }
    } catch (cause) {
      errors = [explain(cause)];
    }
    const shared = configured?.data.settings;
    const all = [...new Set([...networks.values()].flat())].sort();
    return {
      url: shared?.url ?? "",
      identity: shared?.identity ?? "",
      secret: "",
      zone: shared?.zone ?? "",
      mode: shared?.mode === "container" ? "container" : "host",
      hostAddress: shared?.hostAddress ?? "",
      network: shared?.network || firstNetwork,
      scheme: shared?.scheme === "https" ? "https" : "http",
      networks: all,
    };
  }

  async function configure() {
    notice = "";
    formError = "";
    const next = await readSettings();
    form = next;
    opened = JSON.stringify(next);
  }

  async function load() {
    try {
      status = await arcane.call<Status>("status", { lang: i18n.lang });
      if (!form && !editing) errors = [];
    } catch (cause) {
      errors = [explain(cause)];
    }
  }

  async function sync() {
    notice = "";
    busy = true;
    let failures: string[];
    try {
      const { failedEnvironments } = await arcane.call<unknown>("sync", { lang: i18n.lang });
      failures = failedEnvironments.map(({ message }) => message);
    } catch (cause) {
      failures = [explain(cause)];
    }
    await load();
    errors = failures;
    busy = false;
  }

  function labelFromDomain(domain: string) {
    if (!domain) return "";
    if (zone && domain.endsWith("." + zone)) return domain.slice(0, -(zone.length + 1));
    return domain;
  }

  $effect(() => {
    const currentEditing = editing;
    const currentForm = editForm;
    if (!currentEditing || !currentForm) {
      checks = [];
      checkError = "";
      return;
    }
    const tokens = [currentForm.host, ...currentForm.aliases.split(/[\s,;]+/)]
      .map((value) => value.trim())
      .filter(Boolean);
    const environmentId = currentEditing.environmentId;
    const container = currentEditing.container;
    const seq = ++checkSeq;
    if (!tokens.length) {
      checks = [];
      checkError = "";
      return;
    }
    const timer = setTimeout(async () => {
      try {
        const reply = await arcane.call<{ domains: DomainCheck[] }>("check", { domains: tokens, container, lang: i18n.lang }, { environments: [environmentId] });
        if (seq !== checkSeq) return;
        checks = reply.byEnvironment[0]?.data.domains ?? [];
        checkError = reply.failedEnvironments[0]?.message ?? "";
      } catch (cause) {
        if (seq !== checkSeq) return;
        checkError = explain(cause);
      }
    }, 300);
    return () => clearTimeout(timer);
  });

  function editRow(item: RowWithEnvironment) {
    notice = "";
    deleteArmed = false;
    editing = { environmentId: item.environment.id, environmentName: item.environment.name, container: item.container };

    // Prefill with the current effective values, including Proxy Manager host domains when they exist.
    const desired = [item.domain, ...(item.aliases ?? [])].filter(Boolean);
    const npmDomains = item.npmDomains ?? [];
    let domains: string[];
    if (npmDomains.length && item.domain && npmDomains.includes(item.domain)) {
      domains = [...new Set([item.domain, ...(item.aliases ?? []), ...npmDomains])];
    } else if (npmDomains.length && (!item.domain || !desired.some((domain) => npmDomains.includes(domain)))) {
      domains = npmDomains;
    } else {
      domains = desired;
    }
    const host = domains.length ? labelFromDomain(domains[0]) : (item.override?.host ?? "");
    const aliases = domains.slice(1).map(labelFromDomain).join(", ");

    const ports = item.portOptions ?? [];
    const chosenPort = item.override?.port || item.containerPort || 0;
    let portChoice = "__auto__";
    let customPort = "";
    if (chosenPort > 0) {
      if (ports.some((option) => option.containerPort === chosenPort)) {
        portChoice = String(chosenPort);
      } else {
        portChoice = "__custom__";
        customPort = String(chosenPort);
      }
    }

    editForm = {
      host,
      aliases,
      scheme: item.scheme || item.override?.scheme || "http",
      port: portChoice,
      customPort,
      disabled: Boolean(item.override?.disabled),
    };
    openedEdit = JSON.stringify(editForm);
  }

  function closeEdit() {
    editing = undefined;
    editForm = undefined;
    openedEdit = "";
    deleteArmed = false;
  }

  async function saveOverride(event: SubmitEvent) {
    event.preventDefault();
    if (!editing || !editForm) return;
    busy = true;
    const port = editForm.port === "__custom__"
      ? editForm.customPort.trim()
      : (editForm.port === "__auto__" ? "" : editForm.port);
    const payload = {
      container: editing.container,
      host: editForm.host.trim(),
      aliases: editForm.aliases.split(/[\s,;]+/).map((value) => value.trim()).filter(Boolean),
      scheme: editForm.scheme,
      port,
      disabled: editForm.disabled,
      lang: i18n.lang,
    };
    let failures: string[] = [];
    let applied: ApplyResult | undefined;
    notice = "";
    try {
      const reply = await arcane.call<{ action?: string; hostId?: number }>("apply", payload, { environments: [editing.environmentId] });
      failures = reply.failedEnvironments.map(({ environment, message }) => message);
      applied = reply.byEnvironment[0]?.data;
    } catch (cause) {
      failures = [explain(cause)];
    }
    errors = failures;
    busy = false;
    if (failures.length) return;
    if (applied?.action === "created") {
      notice = t(`Utworzono host proxy #${applied.hostId ?? ""} w Proxy Managerze`, `Created proxy host #${applied.hostId ?? ""} in the Proxy Manager`);
    } else if (applied?.action === "updated") {
      notice = t(`Zaktualizowano host proxy #${applied.hostId ?? ""} w Proxy Managerze`, `Updated proxy host #${applied.hostId ?? ""} in the Proxy Manager`);
    } else if (applied?.action === "unchanged") {
      notice = t(`Host proxy #${applied.hostId ?? ""} jest już aktualny`, `Proxy host #${applied.hostId ?? ""} is already up to date`);
    } else if (applied?.action === "skipped") {
      notice = t("Kontener oznaczony jako pominięty — Proxy Manager nie został zmieniony", "Container marked as skipped — the Proxy Manager was not changed");
    }
    closeEdit();
    await load();
  }

  async function deleteHost() {
    if (!editing || !editingRow?.npmHostId) return;
    if (!deleteArmed) {
      deleteArmed = true;
      return;
    }
    busy = true;
    notice = "";
    errors = [];
    const environmentId = editing.environmentId;
    const container = editing.container;
    let failures: string[] = [];
    let result: ApplyResult | undefined;
    try {
      const reply = await arcane.call<{ action?: string; hostId?: number }>("delete", { container, lang: i18n.lang }, { environments: [environmentId] });
      failures = reply.failedEnvironments.map(({ environment, message }) => message);
      result = reply.byEnvironment[0]?.data;
    } catch (cause) {
      failures = [explain(cause)];
    }
    errors = failures;
    busy = false;
    deleteArmed = false;
    if (failures.length) return;
    if (result?.action === "deleted") {
      notice = t(`Usunięto host proxy #${result.hostId ?? ""} z Proxy Managera`, `Deleted proxy host #${result.hostId ?? ""} from the Proxy Manager`);
    }
    closeEdit();
    await load();
  }

  async function resetOverride() {
    if (!editing) return;
    busy = true;
    let failures: string[] = [];
    try {
      const reply = await arcane.call("override", { container: editing.container, reset: true, lang: i18n.lang }, { environments: [editing.environmentId] });
      failures = reply.failedEnvironments.map(({ environment, message }) => message);
    } catch (cause) {
      failures = [explain(cause)];
    }
    errors = failures;
    busy = false;
    if (failures.length) return;
    closeEdit();
    await load();
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (!form) return;
    busy = true;
    errors = [];
    formError = "";
    const payload = {
      url: form.url.trim(),
      identity: form.identity.trim(),
      secret: form.secret,
      zone: form.zone.trim(),
      mode: form.mode,
      hostAddress: form.hostAddress.trim(),
      network: form.network === firstNetwork ? "" : form.network,
      scheme: form.scheme,
      lang: i18n.lang,
    };
    let failures: string[] = [];
    try {
      if (!payload.secret.trim() && configured) {
        const reply = await arcane.call<{ secret: string }>("secret", { lang: i18n.lang }, { environments: [configured.environment.id] });
        payload.secret = reply.byEnvironment[0]?.data.secret ?? "";
      }
      const reply = await arcane.call("save", payload);
      failures = reply.failedEnvironments.map(({ environment, message }) => message);
    } catch (cause) {
      failures = [explain(cause)];
    }
    busy = false;
    if (failures.length) {
      formError = failures.join("; ");
      return;
    }
    formError = "";
    form = undefined;
    await sync();
  }
  onMount(() => {
    // Arcane draws a card around every plugin page.
    Object.assign((window.frameElement as HTMLElement).style, {
      outline: "none",
      background: "none",
      borderRadius: "0",
      marginInline: "-0.25rem",
      width: "calc(100% + 0.5rem)",
    });
    void load().then(async () => {
      if (environments.length && !environments.some(({ data }) => data.settings)) await configure();
    });
    const timer = setInterval(load, 30_000);
    const stopObserving = observeLanguage(() => void load());
    return () => {
      clearInterval(timer);
      stopObserving();
    };
  });
</script>

{#snippet label(id: string, text: string, description: string)}
  <div class="min-w-0">
    <Label for={id} weight="semibold" leading="snug">{text}</Label>
    {#if description}<p id="{id}-help" class="mt-0.5 max-w-[65ch] text-xs-plus leading-5 text-muted-foreground">{description}</p>{/if}
  </div>
{/snippet}

{#snippet mark(state: State)}
  <span class="inline-flex h-5 items-center gap-2 align-bottom">
    <span class={["size-1.5 rounded-full", states[state].dot]}></span>{states[state].label}
  </span>
{/snippet}

<Tooltip.Provider>
  <ButtonTooltip />
  <main class="flex flex-col gap-4 p-1">
    <Alert.Root variant="info" size="sm" class="rounded-lg border border-border/70">
      <Alert.Description><strong>{t("Ręczny zapis.", "Manual apply.")}</strong> {t("Synchronizuj tylko odczytuje kontenery i Proxy Manager. Zapis w edycji tworzy lub aktualizuje host proxy w Proxy Managerze.", "Sync only reads containers and the Proxy Manager. Saving an edit creates or updates the proxy host in the Proxy Manager.")}</Alert.Description>
    </Alert.Root>

    {#if notice}
      <Alert.Root variant="info" size="sm" class="rounded-none border-0 bg-transparent p-0">
        <Alert.Description class="wrap-anywhere">{notice}</Alert.Description>
      </Alert.Root>
    {/if}

    {#each problems as problem (problem)}
      <Alert.Root variant="destructive-subtle" size="sm" class="rounded-none border-0 bg-transparent p-0">
        <Alert.Description class="wrap-anywhere text-destructive!">{problem}</Alert.Description>
      </Alert.Root>
    {/each}

    {#if form}
      <form class="flex flex-col gap-6" onsubmit={save} oninput={() => { if (formError) formError = ""; }}>
        <div class="flex flex-wrap items-center justify-end gap-2">
          {#if JSON.stringify(form) !== opened}<span class="mr-2 text-xs text-warning-foreground">{t("Niezapisane zmiany", "Unsaved changes")}</span>{/if}
          {#if configured}<ArcaneButton action="cancel" onclick={() => { form = undefined; errors = []; formError = ""; }} />{/if}
          <ArcaneButton action="save" type="submit" loading={busy} />
        </div>

        <section class="flex flex-col gap-3">
          <div>
            <h2 class="text-base font-semibold">Nginx Proxy Manager</h2>
            <p class="text-xs-plus leading-5 text-muted-foreground">{t("Nginx Proxy Manager nie ma tokenów API, więc plugin loguje się e-mailem i hasłem administratora oraz zapamiętuje token sesji.", "Nginx Proxy Manager has no API tokens, so the plugin signs in with the admin email and password and caches the session token.")}</p>
          </div>
          <div class={section}>
            <div class={row}>
              {@render label("url", t("Adres URL API Proxy Managera", "Proxy Manager API URL"), t("Bazowy adres API Proxy Managera. Jeśli brakuje /api, zostanie dodane.", "Base URL of the Nginx Proxy Manager API. /api is added when missing."))}
              <Input id="url" aria-describedby="url-help" required placeholder="https://proxy-manager.example.com/api" bind:value={form.url} />
            </div>
            <div class={row}>
              {@render label("identity", t("E-mail", "E-mail"), t("E-mail używany do logowania w Nginx Proxy Manager.", "The email you sign in to Nginx Proxy Manager with."))}
              <Input id="identity" type="email" autocomplete="username" aria-describedby="identity-help" required bind:value={form.identity} />
            </div>
            <div class={row}>
              {@render label("secret", t("Hasło", "Password"), t("Zapisywane w pamięci pluginu na tej maszynie. Puste pole zachowuje zapisane hasło.", "Saved with the plugin storage on this machine. Leave empty to keep the saved password."))}
              <div class="flex flex-col gap-1">
                <Input id="secret" type="password" autocomplete="off" required={!configured} placeholder={configured?.data.settings?.hasSecret ? t("Bez zmian", "Unchanged") : ""} bind:value={form.secret} />
                {#if formError}<p class="m-0 text-xs leading-4 text-destructive">{formError}</p>{/if}
              </div>
            </div>
            <div class={row}>
              {@render label("zone", t("Domena bazowa", "Base domain"), t("Każdy kontener dostaje subdomenę w tej domenie, zgodnie z przekierowaniem w AdGuard.", "Each container gets a subdomain under this domain, matching your AdGuard rewrite."))}
              <Input id="zone" aria-describedby="zone-help" required placeholder="example.com" bind:value={form.zone} />
            </div>
          </div>
        </section>

        <section class="flex flex-col gap-3">
          <div>
            <h2 class="text-base font-semibold">{t("Przekierowanie", "Forwarding")}</h2>
            <p class="text-xs-plus leading-5 text-muted-foreground">{t("Jak Proxy Manager ma docierać do kontenera. Adres hosta używa opublikowanego portu, tak jak istniejące hosty proxy.", "How the Proxy Manager reaches the container. Host address uses the published port, like the existing proxy hosts.")}</p>
          </div>
          <div class={section}>
            <div class={row}>
              {@render label("mode", t("Tryb przekierowania", "Forward mode"), "")}
              <Select.Root type="single" bind:value={form.mode}>
                <Select.Trigger id="mode" class="w-full">
                  <span>{modes.find(({ value }) => value === form?.mode)?.label ?? form?.mode}</span>
                </Select.Trigger>
                <Select.Content>
                  {#each modes as mode (mode.value)}<Select.Item value={mode.value} label={mode.label} />{/each}
                </Select.Content>
              </Select.Root>
            </div>
            {#if form.mode === "host"}
              <div class={row}>
                {@render label("hostAddress", t("Adres hosta", "Host address"), t("Adres IP lub nazwa hosta osiągalna z Proxy Managera. Puste pole = wykryty z istniejących hostów Proxy Managera.", "IP address or hostname that the Proxy Manager can reach. Empty = detected from the existing proxy hosts."))}
                <Input id="hostAddress" placeholder={t("auto (z Proxy Managera)", "auto (from Proxy Manager)")} bind:value={form.hostAddress} />
              </div>
            {/if}
            {#if form.mode === "container"}
              <div class={row}>
                {@render label("network", t("Sieć Dockera", "Docker network"), t("Sieć używana do odczytu IP kontenera. W trybie kontenera wybiera też adres przekierowania; Proxy Manager musi być do niej podłączony.", "Network used to read the container IP. In container mode it also chooses the forward host; the Proxy Manager must be attached to it."))}
                <Select.Root type="single" bind:value={form.network}>
                  <Select.Trigger id="network" class="w-full">
                    <span>{form.network === firstNetwork ? t("Pierwsza sieć z IPv4", "First network with IPv4") : form.network}</span>
                  </Select.Trigger>
                  <Select.Content>
                    <Select.Item value={firstNetwork} label={t("Pierwsza sieć z IPv4", "First network with IPv4")} />
                    {#each [...new Set([...form.networks, ...(form.network && form.network !== firstNetwork ? [form.network] : [])])] as network (network)}
                      <Select.Item value={network} label={network} />
                    {/each}
                  </Select.Content>
                </Select.Root>
              </div>
            {/if}
          </div>
        </section>
      </form>
    {:else if editing && editForm}
      <form class="flex flex-col gap-6" onsubmit={saveOverride}>
        <div class="flex flex-wrap items-center justify-end gap-2">
          {#if JSON.stringify(editForm) !== openedEdit}<span class="mr-2 text-xs text-warning-foreground">{t("Niezapisane zmiany", "Unsaved changes")}</span>{/if}
          {#if editingRow?.npmHostId && (editingRow.state === "exists" || editingRow.state === "differs")}
            <ArcaneButton
              action="base"
              tone="outline-destructive"
              customLabel={deleteArmed ? t("Kliknij ponownie, aby usunąć", "Click again to delete") : t("Usuń host z Proxy Managera", "Delete proxy host")}
              loading={busy}
              onclick={deleteHost}
            />
          {/if}
          {#if editingRow?.override}
            <ArcaneButton action="base" tone="ghost" customLabel={t("Resetuj", "Reset")} loading={busy} onclick={resetOverride} />
          {/if}
          <ArcaneButton action="cancel" onclick={closeEdit} />
          <ArcaneButton action="save" type="submit" loading={busy} />
        </div>

        <section class="flex flex-col gap-3">
          <div>
            <h2 class="text-base font-semibold">{t("Edytuj", "Edit")} {editing.container}</h2>
            <p class="text-xs-plus leading-5 text-muted-foreground">
              {t("Nadpisania zapisują się w pamięci pluginu po nazwie kontenera na środowisku", "Overrides are saved in the plugin storage by container name on")} {editing.environmentName}. {t("Zapis tworzy lub aktualizuje host proxy w Proxy Managerze.", "Saving creates or updates the proxy host in the Proxy Manager.")}
              {#if editingRow?.image}<br />{t("Obraz", "Image")}: <code>{editingRow.image}</code>{/if}
            </p>
          </div>
          <div class={section}>
            <div class={row}>
              {@render label("edit-host", t("Nazwa hosta", "Hostname"), t("Puste pole = nazwa localappiczona automatycznie. Wartość bez kropki zostanie dodana do domeny bazowej; pełna domena musi być pod nią.", "Leave empty to use the derived name. A value without a dot is added to the base domain; a full domain must be under it."))}
              <Input id="edit-host" placeholder={editHostPlaceholder || t("nazwa hosta", "hostname")} bind:value={editForm.host} />
            </div>
            <div class={row}>
              {@render label("edit-aliases", t("Aliasy", "Aliases"), t("Oddzielaj przecinkami lub spacjami. Wskazują na ten sam host proxy w Proxy Managerze. Polskie znaki są zamieniane na ASCII (np. zdjęcia → zdjecia).", "Separate with commas or spaces. They point at the same proxy host in the Proxy Manager. Accents are converted to ASCII."))}
              <div class="flex flex-col gap-1">
                <Input id="edit-aliases" placeholder="alias1, alias2" bind:value={editForm.aliases} />
                {#if editingRow?.aliases?.length}
                  <p class="m-0 text-xs leading-4 text-muted-foreground">{t("Wyliczone aliasy", "Resolved aliases")}: {editingRow.aliases.join(", ")}</p>
                {/if}
              </div>
            </div>
            <div class={row}>
              {@render label("edit-port", t("Port kontenera", "Container port"), t("Port wewnątrz kontenera. Wybierz z listy portów kontenera lub Własny dla portu w trybie host (network_mode: host), którego Docker nie pokazuje.", "Port inside the container. Pick one of the container's ports, or use Custom for a host-network port that Docker does not list."))}
              <div class="flex flex-col gap-2">
                <Select.Root type="single" bind:value={editForm.port}>
                  <Select.Trigger id="edit-port" class="w-full"><span>{portOptionLabel(editForm.port)}</span></Select.Trigger>
                  <Select.Content>
                    <Select.Item value="__auto__" label={t("Auto (wykryj)", "Auto (detect)")} />
                    {#each editPortOptions as option (option.containerPort)}
                      <Select.Item
                        value={String(option.containerPort)}
                        label={`${option.containerPort}${option.publishedPort ? ` (host ${option.publishedPort})` : ""}`}
                      />
                    {/each}
                    <Select.Item value="__custom__" label={t("Własny port…", "Custom port…")} />
                  </Select.Content>
                </Select.Root>
                {#if editForm.port === "__custom__"}
                  <Input id="edit-port-custom" type="text" inputmode="numeric" placeholder={t("np. 8840", "e.g. 8840")} bind:value={editForm.customPort} />
                {/if}
                {#if editingRow?.detail}
                  <p class="m-0 max-w-[65ch] text-xs leading-4 text-muted-foreground">{editingRow.detail}</p>
                {/if}
              </div>
            </div>
            <div class={row}>
              {@render label("edit-scheme", t("Schemat", "Forward scheme"), t("Schemat, którym Proxy Manager łączy się z kontenerem.", "Scheme the Proxy Manager uses to reach the container."))}
              <Select.Root type="single" bind:value={editForm.scheme}>
                <Select.Trigger id="edit-scheme" class="w-full"><span>{editForm.scheme}</span></Select.Trigger>
                <Select.Content>
                  {#each schemes as scheme (scheme)}<Select.Item value={scheme} />{/each}
                </Select.Content>
              </Select.Root>
            </div>
            {#if checks.length || checkError}
              <div class={row}>
                <div class="min-w-0">
                  <Label weight="semibold" leading="snug">{t("Dostępność", "Availability")}</Label>
                  <p class="mt-0.5 max-w-[65ch] text-xs-plus leading-5 text-muted-foreground">{t("Sprawdza hosty proxy w Proxy Managerze i inne kontenery przed zapisem. Istniejący host z tym samym celem jest OK; domena użyta gdzie indziej nie.", "Checks proxy hosts in the Proxy Manager and the other containers before saving. A matching existing host with the same target is fine; a domain used elsewhere is not.")}</p>
                </div>
                <div class="flex flex-col gap-1.5 text-xs">
                  {#if checkError}<p class="m-0 text-destructive">{checkError}</p>{/if}
                  {#each checks as item, index (index)}
                    <div class="flex items-start gap-2">
                      <span class={["mt-1 size-1.5 shrink-0 rounded-full", item.available ? "bg-success" : "bg-destructive"]}></span>
                      <div class="min-w-0">
                        <span class="font-mono">{item.domain || item.input}</span>
                        <span class="text-muted-foreground"> — {item.reason}</span>
                      </div>
                    </div>
                  {/each}
                </div>
              </div>
            {/if}
            <div class="flex items-center justify-between gap-8 px-5 py-4">
              <div class="min-w-0">
                <Label for="edit-disabled" weight="semibold" leading="snug">{t("Pomiń kontener", "Skip container")}</Label>
                <p class="mt-0.5 max-w-[65ch] text-xs-plus leading-5 text-muted-foreground">{t("Nie twórz i nie utrzymuj hosta proxy dla tego kontenera.", "Do not add or keep a proxy host for this container.")}</p>
              </div>
              <Switch id="edit-disabled" bind:checked={editForm.disabled} />
            </div>
          </div>
        </section>
      </form>
    {:else if status}
      <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
        <InputGroup.Root class="rounded-none border-0 bg-transparent shadow-none has-[[data-slot=input-group-control]:focus-visible]:bg-transparent has-[[data-slot=input-group-control]:focus-visible]:shadow-[0_1px_0_var(--ring)] has-[[data-slot=input-group-control]:focus-visible]:ring-0 md:w-64 *:first:pl-0">
          <InputGroup.Addon><SearchIcon /></InputGroup.Addon>
          <InputGroup.Input type="search" aria-label={t("Szukaj", "Search")} placeholder={t("Szukaj…", "Search…")} bind:value={search} />
        </InputGroup.Root>
        <div class="flex flex-wrap gap-x-1 max-md:-mx-2.5">
          {#each counts as { state, count } (state)}
            <ArcaneButton
              action="base"
              size="sm"
              tone="ghost"
              class={["px-2.5 font-normal", selected === state ? "bg-accent" : "text-muted-foreground!"]}
              aria-pressed={selected === state}
              onclick={() => { selected = selected === state ? undefined : state; }}
            >
              <span class={["size-1.5 rounded-full", states[state].dot]}></span>
              {states[state].label}
              <span class="tabular-nums">{count}</span>
            </ArcaneButton>
          {/each}
        </div>
        <div class="ml-auto flex items-center gap-3">
          <label class="flex items-center gap-2 text-xs text-muted-foreground">
            <Switch bind:checked={showAll} />
            {t("Pokaż wszystkie", "Show all")}
          </label>
          <ArcaneButton action="sync" tone="ghost" customLabel={t("Odśwież", "Refresh")} loading={busy} onclick={sync} />
          <ArcaneButton action="base" tone="ghost" size="icon" icon={SettingsIcon} aria-label={t("Ustawienia", "Settings")} onclick={configure} />
        </div>
      </div>

      <div class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
        {#if syncInfo?.url}<span>{t("Proxy Manager", "Proxy Manager")}: <code>{syncInfo.url}</code></span>{/if}
        {#if syncInfo?.zone}<span>{t("domena bazowa", "base domain")}: <code>{syncInfo.zone}</code></span>{/if}
        {#if syncInfo?.mode}<span>{t("tryb", "mode")}: <code>{syncInfo.mode}</code></span>{/if}
        {#if syncInfo?.hostAddress}<span>{t("host", "host")}: <code>{syncInfo.hostAddress}</code></span>{/if}
        {#if syncInfo}<span>{t("hosty Proxy Managera", "Proxy Manager hosts")}: <code>{syncInfo.npmHosts}</code></span><span>{t("ostatni sync", "last sync")}: {fmtTime(syncInfo.synced)}</span>{/if}
      </div>

      <div class="overflow-x-auto">
        <Table.Root>
          <Table.Header>
            <Table.Row class="border-b! *:h-9 *:rounded-none! *:bg-transparent *:first:pl-0 *:last:pr-0">
              <Table.Head>{t("Domena", "Domain")}</Table.Head>
              <Table.Head>{t("Kontener", "Container")}</Table.Head>
              <Table.Head>{t("Status", "Status")}</Table.Head>
              <Table.Head>{t("Cel przekierowania", "Forward target")}</Table.Head>
              <Table.Head>{t("Host Proxy Managera", "Proxy Manager host")}</Table.Head>
              {#if showEnvironment}<Table.Head class="max-md:hidden">{t("Środowisko", "Environment")}</Table.Head>{/if}
              <Table.Head class="w-0"><span class="sr-only">{t("Akcje", "Actions")}</span></Table.Head>
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {#each matches as item (`${item.environment.id}/${item.container}/${item.domain}`)}
              <Table.Row variant="static" class="*:py-2.5 *:first:pl-0 *:last:pr-0">
                <Table.Cell class="font-medium max-md:whitespace-normal max-md:wrap-anywhere">
                  {item.domain || "—"}
                  {#if item.aliases?.length}<div class="text-xs font-normal text-muted-foreground">{item.aliases.join(", ")}</div>{/if}
                  {#if item.network}<div class="text-xs font-normal text-muted-foreground">{t("sieć", "network")}: {item.network}</div>{/if}
                </Table.Cell>
                <Table.Cell>
                  <div title={item.image}>{item.container}</div>
                  {#if item.containerIp || item.project}
                    <div class="text-xs text-muted-foreground">
                      {[item.containerIp && `${item.containerIp}${item.containerPort ? `:${item.containerPort}` : ""}`, item.project].filter(Boolean).join(" · ")}
                    </div>
                  {/if}
                </Table.Cell>
                <Table.Cell>
                  <div title={item.detail}><span class="inline-flex h-5 items-center gap-2"><span class={["size-1.5 rounded-full", states[item.state].dot]}></span>{states[item.state].label}</span></div>
                  {#if item.detail}<div class={["mt-0.5 max-w-72 text-xs leading-4 whitespace-normal wrap-anywhere", item.state === "invalid" || item.state === "duplicate" ? "text-destructive" : "text-muted-foreground"]}>{item.detail}</div>{/if}
                </Table.Cell>
                <Table.Cell>
                  {#if item.targetHost && item.targetPort}
                    <span class="font-mono">{item.scheme}://{item.targetHost}:{item.targetPort}</span>
                    {#if item.publishedPort && item.containerPort && item.publishedPort !== item.containerPort}
                      <div class="text-xs text-muted-foreground">{t("kontener", "container")} {item.containerPort} → {t("host", "host")} {item.publishedPort}</div>
                    {/if}
                  {:else}—{/if}
                </Table.Cell>
                <Table.Cell>
                  {#if item.npmTarget}
                    <span class="font-mono">{item.npmTarget}</span>
                    {#if item.npmHostId}<div class="text-xs text-muted-foreground">{t("Proxy Manager", "Proxy Manager")} #{item.npmHostId}</div>{/if}
                    {#if item.npmDomains?.length}<div class="text-xs text-muted-foreground">{item.npmDomains.join(", ")}</div>{/if}
                  {:else}—{/if}
                </Table.Cell>
                {#if showEnvironment}<Table.Cell class="text-muted-foreground max-md:hidden">{item.environment.name}</Table.Cell>{/if}
                <Table.Cell class="w-0 text-right">
                  <ArcaneButton action="base" tone="ghost" size="sm" customLabel={t("Edytuj", "Edit")} onclick={() => editRow(item)} />
                </Table.Cell>
              </Table.Row>
            {:else}
              <Table.Row variant="static">
                <Table.Cell colspan={columns} class="h-32 text-center text-muted-foreground">
                  {rows.length ? t("Brak pasujących kontenerów", "No matching containers") : t("Brak działających kontenerów", "No running containers")}
                </Table.Cell>
              </Table.Row>
            {/each}
          </Table.Body>
        </Table.Root>
      </div>
    {/if}
  </main>
</Tooltip.Provider>
