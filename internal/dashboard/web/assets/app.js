"use strict";

(() => {
  const d3 = window.d3;
  const app = document.querySelector("#app");
  const REFRESH_INTERVAL_MS = 60_000;
  const TIME_ZONE = "Europe/Warsaw";
  const CALENDAR_SMOOTHING_RADIUS = 2;
  const SERVICE_GROUP_ALIASES = Object.freeze({ BASEN: "Бассейн", SAUNA: "Сауна" });
  const GROUP_COLOR_OVERRIDES = Object.freeze({ BASEN: "#1769ff", SAUNA: "#d85a24" });
  const GROUP_COLOR_PALETTE = ["#7c3aed", "#0f8a78", "#b77900", "#c13584", "#4b6b88", "#9a5132"];
  const COHORTS = [
    { value: "weekday", label: "Будни" },
    { value: "weekend", label: "Выходные" },
    { value: "all", label: "Все" },
    { value: "mon", label: "Пн" },
    { value: "tue", label: "Вт" },
    { value: "wed", label: "Ср" },
    { value: "thu", label: "Чт" },
    { value: "fri", label: "Пт" },
    { value: "sat", label: "Сб" },
    { value: "sun", label: "Вс" },
  ];
  const MONTH_NAMES = ["Январь", "Февраль", "Март", "Апрель", "Май", "Июнь", "Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь"];
  const state = { view: null, refreshFailed: false, requestSerial: 0 };

  if (!d3) {
    renderFatal("Не удалось загрузить встроенный модуль графиков.");
    return;
  }

  load(queryFromURL(), "replace");
  window.addEventListener("popstate", () => load(queryFromURL(), "replace"));
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden && state.view) load(queryFromView(state.view), "replace", true);
  });
  window.setInterval(() => {
    if (!document.hidden && state.view) load(queryFromView(state.view), "replace", true);
  }, REFRESH_INTERVAL_MS);

  async function load(selection, historyMode, background = false) {
    const serial = ++state.requestSerial;
    if (!state.view && !background) renderLoading();
    try {
      const query = requestQuery(selection);
      const response = await fetch(`/api/v1/dashboard${query.size ? `?${query}` : ""}`, {
        headers: { Accept: "application/json" },
        cache: "no-store",
      });
      if (!response.ok) {
        const failure = await response.json().catch(() => ({ error: `HTTP ${response.status}` }));
        throw new Error(failure.error || `HTTP ${response.status}`);
      }
      const view = await response.json();
      if (serial !== state.requestSerial) return;
      state.view = view;
      state.refreshFailed = false;
      syncURL(view.selection, historyMode);
      renderDashboard(view);
    } catch (error) {
      if (serial !== state.requestSerial) return;
      if (state.view) {
        state.refreshFailed = true;
        updateRefreshState();
      } else {
        renderFatal(error instanceof Error ? error.message : "Данные недоступны.");
      }
    }
  }

  function requestQuery(selection) {
    const query = new URLSearchParams();
    if (selection.month) query.set("month", selection.month);
    if (selection.cohort) query.set("cohort", selection.cohort);
    if (selection.selected_date) query.set("selected-date", selection.selected_date);
    if (selection.analysis_start) query.set("analysis-start", selection.analysis_start);
    if (selection.analysis_end) query.set("analysis-end", selection.analysis_end);
    if (selection.service_groups_provided) {
      if (selection.service_groups.length === 0) query.append("group", "");
      else selection.service_groups.forEach((group) => query.append("group", group));
    }
    if (selection.show_sum) query.set("show-sum", "1");
    return query;
  }

  function queryFromURL() {
    const query = new URLSearchParams(window.location.search);
    const groupValues = query.getAll("group");
    const explicitEmpty = groupValues.length === 1 && groupValues[0] === "";
    return {
      month: query.get("month") || "",
      cohort: query.get("cohort") || "",
      selected_date: query.get("selected-date") || "",
      analysis_start: query.get("analysis-start") || "",
      analysis_end: query.get("analysis-end") || "",
      service_groups: explicitEmpty ? [] : groupValues.filter(Boolean),
      service_groups_provided: groupValues.length > 0,
      show_sum: query.get("show-sum") === "1",
    };
  }

  function queryFromView(view) {
    return { ...view.selection, service_groups_provided: true };
  }

  function syncURL(selection, mode) {
    const query = new URLSearchParams({ month: selection.month, cohort: selection.cohort });
    if (selection.selected_date) query.set("selected-date", selection.selected_date);
    if (selection.analysis_start) query.set("analysis-start", selection.analysis_start);
    if (selection.analysis_end) query.set("analysis-end", selection.analysis_end);
    if (selection.service_groups.length === 0) query.append("group", "");
    else selection.service_groups.forEach((group) => query.append("group", group));
    if (selection.show_sum) query.set("show-sum", "1");
    const url = `${window.location.pathname}?${query}`;
    const current = `${window.location.pathname}${window.location.search}`;
    if (mode === "push" && url !== current) window.history.pushState(null, "", url);
    else window.history.replaceState(null, "", url);
  }

  function renderLoading() {
    app.innerHTML = `<main class="state-screen"><section class="state-card"><span class="kicker">OCTOPUS / DATA</span><h1>Загрузка истории</h1><p>Собираем профили загруженности.</p></section></main>`;
  }

  function renderFatal(message) {
    app.innerHTML = `<main class="state-screen"><section class="state-card"><span class="kicker">OCTOPUS / ERROR</span><h1>Dashboard недоступен</h1><p>${escapeHTML(message)}</p><button class="retry-button" type="button">Повторить</button></section></main>`;
    app.querySelector(".retry-button")?.addEventListener("click", () => load(queryFromURL(), "replace"));
  }

  function renderDashboard(view) {
    removeTooltips();
    const active = activeGroups(view);
    const hasHistory = Boolean(view.selection.selected_date);
    app.innerHTML = `
      <main class="dashboard-shell">
        ${renderHeader(view)}
        ${renderServiceControls(view)}
        ${hasHistory ? renderDataPanels(view, active) : renderNoData(view)}
        ${renderStatusBar(view)}
      </main>`;
    wireControls(view);
    if (hasHistory && active.length) {
      drawOverview(view, active);
      drawSelectedDay(view, active);
    }
  }

  function renderHeader(view) {
    return `
      <header class="app-header">
        <div class="identity">
          <span class="identity-mark" aria-hidden="true">OCT</span>
          <div><strong>ЗАГРУЖЕННОСТЬ</strong><span>GOS SUCHY LAS / ${escapeHTML(view.time_zone)}</span></div>
        </div>
        <div class="header-reading"><span>ОБНОВЛЕНО</span><strong>${formatGenerated(view.generated_at_utc)}</strong></div>
      </header>`;
  }

  function renderServiceControls(view) {
    const selected = new Set(view.selection.service_groups);
    const sumAvailable = selected.size >= 2 && view.sum;
    const sumValue = sumAvailable ? currentValue(view.sum.current) : "—";
    return `
      <section class="service-control-bar" aria-label="Показываемые service groups">
        <div class="service-toggle-list">
          ${view.service_groups.map((group) => serviceToggle(group, selected.has(group.id))).join("")}
        </div>
        <button class="sum-toggle${view.selection.show_sum && sumAvailable ? " is-active" : ""}" type="button" data-sum-toggle aria-pressed="${Boolean(view.selection.show_sum && sumAvailable)}" ${sumAvailable ? "" : "disabled"} title="Арифметическая сумма выбранных групп; она не означает уникальных посетителей">
          <span>Σ выбранных</span><strong>${sumValue}</strong><small>НЕ УНИКАЛЬНЫЕ ПОСЕТИТЕЛИ</small>
        </button>
      </section>`;
  }

  function serviceToggle(group, active) {
    const meta = groupMeta(group.id);
    const current = currentValue(group.current);
    const observed = group.current.observed_at_utc ? formatObservationTime(group.current.observed_at_utc) : "нет наблюдений";
    const freshness = freshnessLabel(group.current.freshness);
    return `
      <button class="service-toggle ${groupClass(group.id)}${active ? " is-active" : ""}${meta.localized ? "" : " is-unmapped"}" type="button" data-service-group="${escapeHTML(group.id)}" aria-pressed="${active}" title="${escapeHTML(`${meta.label}: ${current}; ${freshness}, ${observed}`)}">
        <i aria-hidden="true"></i>
        <span><strong>${escapeHTML(meta.label)}</strong><small>${meta.localized ? escapeHTML(group.id) : "UNMAPPED · RAW ID"}</small></span>
        <b>${current}</b>
      </button>`;
  }

  function renderAnalysisControls(view) {
    const dayCount = maximumCohortDayCount(view);
    const sampleClass = dayCount < 3 ? " is-warning" : "";
    return `
      <section class="analysis-toolbar" aria-label="Параметры типичной загрузки">
        <div class="analysis-group analysis-cohort-group">
          <span class="control-label">КАКИЕ ДНИ</span>
          <div class="cohort-chips">${COHORTS.map((item) => cohortButton(item, view.selection.cohort)).join("")}</div>
        </div>
        <div class="analysis-group analysis-range-group">
          <span class="control-label">ПЕРИОД АНАЛИЗА · ВКЛЮЧИТЕЛЬНО</span>
          <div class="analysis-date-fields">
            <label><span>С</span><input type="date" data-analysis-start value="${view.selection.analysis_start}" min="${view.available.first_date}" max="${view.available.last_date}" aria-label="Начало периода анализа"></label>
            <span class="date-separator">—</span>
            <label><span>ПО</span><input type="date" data-analysis-end value="${view.selection.analysis_end}" min="${view.available.first_date}" max="${view.available.last_date}" aria-label="Конец периода анализа"></label>
          </div>
        </div>
        <div class="analysis-summary${sampleClass}">
          <strong>${escapeHTML(cohortLabel(view.selection.cohort))} · ${formatDateShort(view.selection.analysis_start)}—${formatDateShort(view.selection.analysis_end)}</strong>
          <span>${dayCount} ${pluralDays(dayCount)}${analysisSampleNote(dayCount)}</span>
        </div>
      </section>`;
  }

  function cohortButton(item, active) {
    return `<button class="cohort-chip${item.value === active ? " is-active" : ""}" type="button" data-cohort="${item.value}" aria-pressed="${item.value === active}">${item.label}</button>`;
  }

  function renderDataPanels(view, active) {
    return `
      <section class="panel overview-panel">
        ${panelHeader(`TYPICAL PROFILE / MEDIAN + 50%/80% / ${cohortLabel(view.selection.cohort)}`, "Типичная загрузка", renderLegend(view, active))}
        ${renderAnalysisControls(view)}
        ${active.length ? `<div id="overview-chart" class="chart chart-large"></div>` : renderNoGroups()}
      </section>
      <div class="lower-grid">
        ${renderCalendarPanel(view, active)}
        <section class="panel selected-panel">
          ${panelHeader("RAW OBSERVATIONS", formatDateLong(view.selection.selected_date), renderLegend(view, active))}
          ${active.length ? `<div id="selected-chart" class="chart selected-chart"></div>` : renderNoGroups()}
        </section>
      </div>`;
  }

  function panelHeader(kicker, title, trailing = "") {
    return `<header class="panel-header"><div><span class="kicker">${escapeHTML(kicker)}</span><h2>${escapeHTML(title)}</h2></div>${trailing}</header>`;
  }

  function renderLegend(view, active) {
    if (!active.length) return "";
    return `<div class="chart-legend">${active.map((group) => `<span class="${groupClass(group.id)}"><i></i>${escapeHTML(group.id)}</span>`).join("")}${view.selection.show_sum ? `<span class="sum-key"><i></i>Σ ВЫБРАННЫХ</span>` : ""}</div>`;
  }

  function renderNoGroups() {
    return `<div class="no-groups"><strong>Нет активных линий</strong><span>Выберите одну или несколько service groups выше.</span></div>`;
  }

  function renderCalendarPanel(view, active) {
    const [year, monthNumber] = view.selection.month.split("-").map(Number);
    const firstDay = new Date(Date.UTC(year, monthNumber - 1, 1));
    const blanks = Array.from({ length: mondayIndex(firstDay.getUTCDay()) }, () => `<span class="calendar-blank"></span>`).join("");
    const cells = view.calendar.map((day) => calendarCell(day, Number(day.date.slice(-2)), view, active)).join("");
    return `
      <section class="panel calendar-panel">
        ${panelHeader("CALENDAR", `${MONTH_NAMES[monthNumber - 1]} ${year}`, renderMonthNavigation(view))}
        <div class="weekdays">${["ПН", "ВТ", "СР", "ЧТ", "ПТ", "СБ", "ВС"].map((day) => `<span>${day}</span>`).join("")}</div>
        <div class="calendar-grid">${blanks}${cells}</div>
        <footer class="calendar-key">${active.map((group) => `<span class="${groupClass(group.id)}"><i></i>${escapeHTML(group.id)}</span>`).join("")}${view.selection.show_sum ? `<span class="sum-key"><i></i>Σ ВЫБРАННЫХ</span>` : ""}<small>Масштаб стабилен отдельно для каждой группы.</small></footer>
      </section>`;
  }

  function renderMonthNavigation(view) {
    const previousDisabled = !view.available.first_month || view.selection.month <= view.available.first_month;
    const nextDisabled = !view.available.last_month || view.selection.month >= view.available.last_month;
    return `<div class="month-navigation"><button type="button" data-month-step="-1" ${previousDisabled ? "disabled" : ""} aria-label="Предыдущий месяц">←</button><button type="button" data-month-step="1" ${nextDisabled ? "disabled" : ""} aria-label="Следующий месяц">→</button></div>`;
  }

  function calendarCell(day, dayNumber, view, active) {
    const selected = day.date === view.selection.selected_date;
    const empty = !day.has_data;
    return `
      <button class="calendar-day${empty ? " is-empty" : ""}${day.has_data && !day.selectable ? " is-outside" : ""}${selected ? " is-selected" : ""}" type="button" data-date="${day.date}" ${day.selectable ? "" : "disabled"} aria-pressed="${selected}" title="${escapeHTML(calendarTitle(day))}">
        <span>${dayNumber}</span>
        <div class="calendar-sparkline">${renderCalendarSparkline(day, view, active)}</div>
      </button>`;
  }

  function calendarTitle(day) {
    if (!day.has_data) return "Нет данных";
    return `Покрытие polls: ${Math.round(day.poll_coverage * 100)}%${day.complete ? " · полный день" : ""}`;
  }

  function renderCalendarSparkline(day, view, active) {
    if (!active.length) return "";
    const width = 100;
    const height = 34;
    const x = d3.scaleLinear().domain([view.calendar_chart.start_minute, view.calendar_chart.end_minute]).range([0, width]);
    const definitions = [];
    const areas = [];
    const lines = [];
    active.forEach((group) => {
      const raw = calendarGroup(day, group.id)?.points || [];
      const points = smoothCalendarPoints(raw);
      const y = d3.scaleLinear().domain([0, Math.max(1, group.calendar_maximum_people)]).range([height - 1, 2]);
      const line = segmentedLine(x, y, "people_count", 1.5);
      const area = segmentedArea(x, y, "people_count", height);
      const gradientId = `spark-${stringHash(`${day.date}:${group.id}`)}`;
      definitions.push(`<linearGradient id="${gradientId}" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="${groupMeta(group.id).color}" stop-opacity="0.22"></stop><stop offset="100%" stop-color="${groupMeta(group.id).color}" stop-opacity="0.015"></stop></linearGradient>`);
      splitSegments(points).forEach((segment) => {
        areas.push(`<path class="calendar-spark-area" d="${area(segment) || ""}" fill="url(#${gradientId})"></path>`);
        lines.push(`<path class="calendar-spark-halo" d="${line(segment) || ""}"></path><path class="calendar-spark-line" d="${line(segment) || ""}" stroke="${groupMeta(group.id).color}"></path>`);
      });
    });
    if (view.selection.show_sum && active.length >= 2) {
      const points = smoothCalendarPoints(strictCalendarSum(day, active.map((group) => group.id)));
      const sumMaximum = calendarSumMaximum(view, active.map((group) => group.id));
      const y = d3.scaleLinear().domain([0, sumMaximum]).range([height - 1, 2]);
      const line = segmentedLine(x, y, "people_count", 1.5);
      splitSegments(points).forEach((segment) => lines.push(`<path class="calendar-spark-halo calendar-spark-sum" d="${line(segment) || ""}"></path><path class="calendar-spark-line calendar-spark-sum" d="${line(segment) || ""}" stroke="#18212a"></path>`));
    }
    return `<svg viewBox="0 0 ${width} ${height}" preserveAspectRatio="none" aria-hidden="true"><defs>${definitions.join("")}</defs><line class="calendar-spark-baseline" x1="0" x2="${width}" y1="${height - 0.5}" y2="${height - 0.5}"></line>${areas.join("")}${lines.join("")}</svg>`;
  }

  function smoothCalendarPoints(points) {
    return splitSegments(points).flatMap((segment) => segment.map((point, index) => {
      let weightedTotal = 0;
      let totalWeight = 0;
      for (let offset = -CALENDAR_SMOOTHING_RADIUS; offset <= CALENDAR_SMOOTHING_RADIUS; offset += 1) {
        const candidate = segment[index + offset];
        if (!candidate) continue;
        const weight = CALENDAR_SMOOTHING_RADIUS + 1 - Math.abs(offset);
        weightedTotal += candidate.people_count * weight;
        totalWeight += weight;
      }
      return { ...point, people_count: weightedTotal / totalWeight, break_before: index === 0 && point.break_before };
    }));
  }

  function strictCalendarSum(day, groupIDs) {
    const maps = groupIDs.map((id) => new Map((calendarGroup(day, id)?.points || []).map((point) => [point.minute_of_day, point.people_count])));
    if (!maps.length) return [];
    const minutes = [...maps[0].keys()].filter((minute) => maps.every((map) => map.has(minute))).sort((left, right) => left - right);
    return minutes.map((minute, index) => ({
      minute_of_day: minute,
      people_count: d3.sum(maps, (map) => map.get(minute)),
      break_before: index > 0 && minute - minutes[index - 1] > 15,
    }));
  }

  function calendarSumMaximum(view, groupIDs) {
    return Math.max(1, d3.max(view.calendar.flatMap((day) => strictCalendarSum(day, groupIDs)), (point) => point.people_count) || 1);
  }

  function renderNoData(view) {
    return `<section class="panel no-data-state"><span class="kicker">NO HISTORY</span><h1>Истории пока недостаточно</h1><p>Dashboard появится после первого сохранённого service-group count. Отсутствующая группа не превращается в ноль.</p></section>`;
  }

  function renderStatusBar(view) {
    const failed = state.refreshFailed;
    return `<footer class="status-bar${failed ? " is-error" : ""}"><span class="status-dot"></span><strong data-refresh-label>${failed ? "ОБНОВЛЕНИЕ НЕ УДАЛОСЬ · ПОКАЗАНЫ ПОСЛЕДНИЕ ДАННЫЕ" : "LIVE · АВТООБНОВЛЕНИЕ 60 С"}</strong><span>${escapeHTML(view.time_zone)} · POLL ${formatDuration(view.poll_interval_seconds)}</span></footer>`;
  }

  function updateRefreshState() {
    const status = app.querySelector(".status-bar");
    if (!status) return;
    status.classList.toggle("is-error", state.refreshFailed);
    const label = status.querySelector("[data-refresh-label]");
    if (label) label.textContent = state.refreshFailed ? "ОБНОВЛЕНИЕ НЕ УДАЛОСЬ · ПОКАЗАНЫ ПОСЛЕДНИЕ ДАННЫЕ" : "LIVE · АВТООБНОВЛЕНИЕ 60 С";
  }

  function wireControls(view) {
    app.querySelectorAll("[data-service-group]").forEach((button) => {
      button.addEventListener("click", () => {
        const group = button.dataset.serviceGroup;
        const selected = new Set(view.selection.service_groups);
        if (selected.has(group)) selected.delete(group);
        else selected.add(group);
        const groups = view.service_groups.map((item) => item.id).filter((id) => selected.has(id));
        load({ ...view.selection, service_groups: groups, service_groups_provided: true, show_sum: groups.length >= 2 && view.selection.show_sum }, "push");
      });
    });
    app.querySelector("[data-sum-toggle]")?.addEventListener("click", () => {
      if (view.selection.service_groups.length < 2) return;
      load({ ...view.selection, service_groups_provided: true, show_sum: !view.selection.show_sum }, "push");
    });
    app.querySelectorAll("[data-cohort]").forEach((button) => {
      button.addEventListener("click", () => load({ ...view.selection, cohort: button.dataset.cohort, service_groups_provided: true }, "push"));
    });
    app.querySelectorAll("[data-analysis-start], [data-analysis-end]").forEach((input) => {
      input.addEventListener("change", () => {
        let start = app.querySelector("[data-analysis-start]").value;
        let end = app.querySelector("[data-analysis-end]").value;
        if (!start || !end) return;
        if (start > end) {
          if (input.hasAttribute("data-analysis-start")) end = start;
          else start = end;
        }
        load({ ...view.selection, analysis_start: start, analysis_end: end, service_groups_provided: true }, "push");
      });
    });
    app.querySelectorAll("[data-date]:not(:disabled)").forEach((button) => {
      button.addEventListener("click", () => load({ ...view.selection, selected_date: button.dataset.date, service_groups_provided: true }, "push"));
    });
    app.querySelectorAll("[data-month-step]:not(:disabled)").forEach((button) => {
      button.addEventListener("click", () => load({ ...view.selection, month: shiftMonth(view.selection.month, Number(button.dataset.monthStep)), selected_date: "", service_groups_provided: true }, "push"));
    });
  }

  function drawOverview(view, active) {
    const chart = createChart("#overview-chart", view.overview_chart, 330, 1120, "overview");
    active.forEach((group) => drawSeriesInterval(chart, group.aggregate, "p10", "p90", groupMeta(group.id).color, false, "is-outer"));
    if (view.selection.show_sum && view.sum) drawSeriesInterval(chart, view.sum.aggregate, "p10", "p90", "#18212a", true, "is-outer");
    active.forEach((group) => drawSeriesInterval(chart, group.aggregate, "p25", "p75", groupMeta(group.id).color, false, "is-inner"));
    if (view.selection.show_sum && view.sum) drawSeriesInterval(chart, view.sum.aggregate, "p25", "p75", "#18212a", true, "is-inner");
    active.forEach((group) => drawSeriesLine(chart, group.aggregate, "median", groupMeta(group.id).color, false));
    if (view.selection.show_sum && view.sum) drawSeriesLine(chart, view.sum.aggregate, "median", "#18212a", true);
    wireChartTooltip(chart, (minute) => overviewTooltip(view, active, minute));
  }

  function drawSelectedDay(view, active) {
    const chart = createChart("#selected-chart", view.observation_chart, 280, 900, "selected");
    active.forEach((group) => {
      const points = selectedGroup(view, group.id)?.points || [];
      drawSeriesArea(chart, points, "people_count", groupMeta(group.id).color, `selected-${group.id}`);
    });
    active.forEach((group) => drawSeriesLine(chart, selectedGroup(view, group.id)?.points || [], "people_count", groupMeta(group.id).color, false));
    if (view.selection.show_sum && view.sum) drawSeriesLine(chart, view.sum.selected_day, "people_count", "#18212a", true);
    wireChartTooltip(chart, (minute) => selectedTooltip(view, active, minute));
  }

  function createChart(selector, domain, height, width, key) {
    const margin = { top: 18, right: 24, bottom: 38, left: 44 };
    const x = d3.scaleLinear().domain([domain.start_minute, domain.end_minute]).range([margin.left, width - margin.right]);
    const y = d3.scaleLinear().domain([0, domain.y_maximum]).nice().range([height - margin.bottom, margin.top]);
    const svg = d3.select(selector).append("svg").attr("viewBox", `0 0 ${width} ${height}`).attr("role", "img").attr("aria-label", "График загруженности по времени");
    const defs = svg.append("defs");
    const clipId = `clip-${key}`;
    defs.append("clipPath").attr("id", clipId).append("rect").attr("x", margin.left).attr("y", margin.top).attr("width", width - margin.left - margin.right).attr("height", height - margin.top - margin.bottom);
    svg.append("g").selectAll("line").data(y.ticks(4)).join("line").attr("class", "grid-line").attr("x1", margin.left).attr("x2", width - margin.right).attr("y1", (tick) => y(tick)).attr("y2", (tick) => y(tick));
    const tickStep = domain.end_minute - domain.start_minute > 12 * 60 ? 2 * 60 : 60;
    const tickStart = Math.ceil(domain.start_minute / tickStep) * tickStep;
    svg.append("g").attr("class", "axis").attr("transform", `translate(0,${height - margin.bottom})`).call(d3.axisBottom(x).tickValues(d3.range(tickStart, domain.end_minute + 1, tickStep)).tickFormat(formatMinute).tickSize(0));
    svg.append("g").attr("class", "axis").attr("transform", `translate(${margin.left},0)`).call(d3.axisLeft(y).ticks(4).tickSize(0));
    const plot = svg.append("g").attr("clip-path", `url(#${clipId})`);
    return { svg, defs, plot, x, y, width, height, margin, domain };
  }

  function drawSeriesArea(chart, points, valueKey, color, gradientKey) {
    const gradientId = `gradient-${stringHash(gradientKey)}`;
    const gradient = chart.defs.append("linearGradient").attr("id", gradientId).attr("x1", "0").attr("y1", "0").attr("x2", "0").attr("y2", "1");
    gradient.append("stop").attr("offset", "0%").attr("stop-color", color).attr("stop-opacity", 0.24);
    gradient.append("stop").attr("offset", "58%").attr("stop-color", color).attr("stop-opacity", 0.09);
    gradient.append("stop").attr("offset", "100%").attr("stop-color", color).attr("stop-opacity", 0.015);
    const area = d3.area().defined((point) => point[valueKey] != null).x((point) => chart.x(pointMinute(point))).y0(chart.y(0)).y1((point) => chart.y(point[valueKey])).curve(d3.curveMonotoneX);
    splitSegments(points).forEach((segment) => chart.plot.append("path").datum(segment).attr("class", "chart-area").attr("d", area).attr("fill", `url(#${gradientId})`));
  }

  function drawSeriesInterval(chart, points, lowerKey, upperKey, color, sum, intervalClass) {
    if (!points.some((point) => point[lowerKey] != null && point[upperKey] != null)) return;
    const area = d3.area()
      .defined((point) => point[lowerKey] != null && point[upperKey] != null)
      .x((point) => chart.x(pointMinute(point)))
      .y0((point) => chart.y(point[lowerKey]))
      .y1((point) => chart.y(point[upperKey]))
      .curve(d3.curveMonotoneX);
    chart.plot.append("path")
      .datum(points)
      .attr("class", `chart-interval ${intervalClass}${sum ? " is-sum" : ""}`)
      .attr("d", area)
      .attr("fill", color);
  }

  function drawSeriesLine(chart, points, valueKey, color, sum) {
    const line = d3.line().defined((point) => point[valueKey] != null).x((point) => chart.x(pointMinute(point))).y((point) => chart.y(point[valueKey])).curve(d3.curveMonotoneX);
    splitSegments(points).forEach((segment) => {
      chart.plot.append("path").datum(segment).attr("class", `chart-line-halo${sum ? " is-sum" : ""}`).attr("d", line);
      chart.plot.append("path").datum(segment).attr("class", `chart-line${sum ? " is-sum" : ""}`).attr("d", line).attr("stroke", color);
    });
  }

  function wireChartTooltip(chart, content) {
    const tooltip = d3.select("body").append("div").attr("class", "chart-tooltip").attr("role", "tooltip");
    const focus = chart.svg.append("line").attr("class", "focus-line").attr("y1", chart.margin.top).attr("y2", chart.height - chart.margin.bottom).style("display", "none");
    const target = chart.svg.append("rect").attr("class", "chart-hit-target").attr("x", chart.margin.left).attr("y", chart.margin.top).attr("width", chart.width - chart.margin.left - chart.margin.right).attr("height", chart.height - chart.margin.top - chart.margin.bottom).attr("tabindex", 0);
    let focusedMinute = null;
    const show = (minute, clientX, clientY) => {
      const bounded = Math.max(chart.domain.start_minute, Math.min(chart.domain.end_minute, Math.round(minute / 15) * 15));
      focusedMinute = bounded;
      focus.attr("x1", chart.x(bounded)).attr("x2", chart.x(bounded)).style("display", null);
      tooltip.html(`<b>${formatMinute(bounded)}</b>${content(bounded)}`).style("left", `${clientX}px`).style("top", `${clientY}px`).classed("is-visible", true);
    };
    const hide = () => { focus.style("display", "none"); tooltip.classed("is-visible", false); focusedMinute = null; };
    target.on("mouseleave blur", hide).on("mousemove", (event) => {
      const [pointerX] = d3.pointer(event);
      show(chart.x.invert(pointerX), event.clientX, event.clientY);
    }).on("focus", (event) => {
      const minute = Math.round((chart.domain.start_minute + chart.domain.end_minute) / 30) * 15;
      const box = event.currentTarget.getBoundingClientRect();
      show(minute, box.left + box.width / 2, box.top + 12);
    }).on("keydown", (event) => {
      if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
      event.preventDefault();
      const next = (focusedMinute ?? chart.domain.start_minute) + (event.key === "ArrowRight" ? 15 : -15);
      const box = event.currentTarget.getBoundingClientRect();
      show(next, box.left + ((chart.x(next) - chart.margin.left) / (chart.width - chart.margin.left - chart.margin.right)) * box.width, box.top + 12);
    });
  }

  function overviewTooltip(view, active, minute) {
    const lines = active.map((group) => {
      const point = nearestPoint(group.aggregate, minute);
      return tooltipLine(group.id, aggregateTooltipValue(point));
    });
    if (view.selection.show_sum && view.sum) {
      const point = nearestPoint(view.sum.aggregate, minute);
      lines.push(`<span class="sum-tooltip"><i></i>Σ: <strong>${aggregateTooltipValue(point)}</strong></span>`);
    }
    return lines.join("");
  }

  function aggregateTooltipValue(point) {
    if (!point || point.median == null) return "—";
    const intervals = point.p25 == null ? "" : ` · 50% ${round(point.p25)}–${round(point.p75)} · 80% ${round(point.p10)}–${round(point.p90)}`;
    return `${round(point.median)}${intervals} · n=${point.contributing_days}`;
  }

  function selectedTooltip(view, active, minute) {
    const lines = active.map((group) => tooltipLine(group.id, nearestSelectedValue(selectedGroup(view, group.id)?.points || [], minute)));
    if (view.selection.show_sum && view.sum) lines.push(`<span class="sum-tooltip"><i></i>Σ: <strong>${nearestSelectedValue(view.sum.selected_day, minute)}</strong></span>`);
    return lines.join("");
  }

  function tooltipLine(groupID, value) {
    return `<span class="${groupClass(groupID)}"><i></i>${escapeHTML(groupID)}: <strong>${escapeHTML(value)}</strong></span>`;
  }

  function nearestSelectedValue(points, minute) {
    const candidates = points.filter((point) => point.people_count != null);
    if (!candidates.length) return "—";
    const point = candidates.reduce((best, candidate) => Math.abs(candidate.minute_of_day - minute) < Math.abs(best.minute_of_day - minute) ? candidate : best);
    return Math.abs(point.minute_of_day - minute) <= 8 ? String(point.people_count) : "—";
  }

  function splitSegments(points) {
    const segments = [];
    let current = [];
    points.forEach((point) => {
      const value = point.median !== undefined ? point.median : point.people_count;
      if (value == null || point.break_before) {
        if (current.length) segments.push(current);
        current = [];
      }
      if (value != null) current.push(point);
    });
    if (current.length) segments.push(current);
    return segments;
  }

  function segmentedLine(x, y, valueKey) {
    return d3.line().x((point) => x(point.minute_of_day)).y((point) => y(point[valueKey])).curve(d3.curveMonotoneX);
  }

  function segmentedArea(x, y, valueKey, baseline) {
    return d3.area().x((point) => x(point.minute_of_day)).y0(baseline).y1((point) => y(point[valueKey])).curve(d3.curveMonotoneX);
  }

  function activeGroups(view) {
    const selected = new Set(view.selection.service_groups);
    return view.service_groups.filter((group) => selected.has(group.id));
  }

  function selectedGroup(view, groupID) {
    return view.selected_day.find((group) => group.service_group === groupID);
  }

  function calendarGroup(day, groupID) {
    return day.groups.find((group) => group.service_group === groupID);
  }

  function nearestPoint(points, minute) {
    const index = Math.round(minute / 15);
    return points.find((point) => point.minute_of_day === index * 15);
  }

  function maximumCohortDayCount(view) {
    const selected = activeGroups(view);
    const values = selected.map((group) => group.cohort_day_count);
    if (view.selection.show_sum && view.sum) values.push(view.sum.cohort_day_count);
    return d3.max(values) || 0;
  }

  function groupMeta(groupID) {
    return { label: SERVICE_GROUP_ALIASES[groupID] || groupID, localized: Object.hasOwn(SERVICE_GROUP_ALIASES, groupID), color: groupColor(groupID) };
  }

  function groupColor(groupID) {
    if (GROUP_COLOR_OVERRIDES[groupID]) return GROUP_COLOR_OVERRIDES[groupID];
    return GROUP_COLOR_PALETTE[hashNumber(groupID) % GROUP_COLOR_PALETTE.length];
  }

  function groupClass(groupID) {
    if (groupID === "BASEN") return "group-color-basen";
    if (groupID === "SAUNA") return "group-color-sauna";
    return `group-color-${hashNumber(groupID) % GROUP_COLOR_PALETTE.length}`;
  }

  function currentValue(current) {
    return current?.people_count == null ? "—" : formatInteger(current.people_count);
  }

  function freshnessLabel(value) {
    if (value === "fresh") return "свежее значение";
    if (value === "stale") return "устаревшее значение";
    return "значение недоступно";
  }

  function shiftMonth(value, amount) {
    const [year, month] = value.split("-").map(Number);
    const date = new Date(Date.UTC(year, month - 1 + amount, 1));
    return `${date.getUTCFullYear()}-${String(date.getUTCMonth() + 1).padStart(2, "0")}`;
  }

  function pointMinute(point) {
    return point.minute_of_day;
  }

  function round(value) {
    return String(Math.round(value));
  }

  function formatInteger(value) {
    return new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 0 }).format(value);
  }

  function formatMinute(minute) {
    const normalized = Math.max(0, Math.min(24 * 60, Math.round(minute)));
    return `${String(Math.floor(normalized / 60)).padStart(2, "0")}:${String(normalized % 60).padStart(2, "0")}`;
  }

  function formatDateLong(value) {
    const date = new Date(`${value}T12:00:00Z`);
    return new Intl.DateTimeFormat("ru-RU", { weekday: "long", day: "numeric", month: "long", year: "numeric", timeZone: "UTC" }).format(date);
  }

  function formatDateShort(value) {
    const date = new Date(`${value}T12:00:00Z`);
    return new Intl.DateTimeFormat("ru-RU", { day: "2-digit", month: "short", year: "numeric", timeZone: "UTC" }).format(date).replace(/\s*г\.$/, "");
  }

  function formatObservationTime(value) {
    return new Intl.DateTimeFormat("ru-RU", { hour: "2-digit", minute: "2-digit", timeZone: TIME_ZONE }).format(new Date(value));
  }

  function formatGenerated(value) {
    return new Intl.DateTimeFormat("ru-RU", { hour: "2-digit", minute: "2-digit", second: "2-digit", timeZone: TIME_ZONE }).format(new Date(value));
  }

  function formatDuration(seconds) {
    if (seconds % 60 === 0) return `${seconds / 60} МИН`;
    return `${seconds} С`;
  }

  function cohortLabel(value) {
    const item = COHORTS.find((cohort) => cohort.value === value);
    if (value === "all") return "Все дни";
    return item?.label || value;
  }

  function pluralDays(count) {
    const mod10 = count % 10;
    const mod100 = count % 100;
    if (mod10 === 1 && mod100 !== 11) return "день";
    if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return "дня";
    return "дней";
  }

  function analysisSampleNote(count) {
    if (count === 0) return " · нет подходящих дней — линия отсутствует";
    if (count === 1) return " · одно наблюдение, типичный профиль ещё ненадёжен";
    if (count === 2) return " · малая выборка, медиана пока нестабильна";
    return " в типичном профиле";
  }

  function mondayIndex(day) {
    return day === 0 ? 6 : day - 1;
  }

  function hashNumber(value) {
    let hash = 0;
    for (const character of value) hash = (hash * 31 + character.charCodeAt(0)) >>> 0;
    return hash;
  }

  function stringHash(value) {
    return hashNumber(value).toString(36);
  }

  function removeTooltips() {
    document.querySelectorAll(".chart-tooltip").forEach((tooltip) => tooltip.remove());
  }

  function escapeHTML(value) {
    return String(value).replace(/[&<>'"]/g, (character) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", "'": "&#39;", '"': "&quot;" })[character]);
  }
})();
