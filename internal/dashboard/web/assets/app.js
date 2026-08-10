"use strict";

(() => {
  const d3 = window.d3;
  const app = document.querySelector("#app");
  const REFRESH_INTERVAL_MS = 60_000;
  const TIME_ZONE = "Europe/Warsaw";
  const COHORTS = [
    { value: "weekday", label: "Будни", group: "group" },
    { value: "weekend", label: "Выходные", group: "group" },
    { value: "all", label: "Все", group: "group" },
    { value: "mon", label: "Пн", group: "day" },
    { value: "tue", label: "Вт", group: "day" },
    { value: "wed", label: "Ср", group: "day" },
    { value: "thu", label: "Чт", group: "day" },
    { value: "fri", label: "Пт", group: "day" },
    { value: "sat", label: "Сб", group: "day" },
    { value: "sun", label: "Вс", group: "day" },
  ];
  const WEEKDAY_INDEX = { mon: 0, tue: 1, wed: 2, thu: 3, fri: 4, sat: 5, sun: 6 };
  const state = {
    view: null,
    refreshFailed: false,
    requestSerial: 0,
  };

  if (!d3) {
    renderFatal("Не удалось загрузить встроенный модуль графиков.");
    return;
  }

  load(queryFromURL(), "replace");
  window.addEventListener("popstate", () => load(queryFromURL(), "replace"));
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden && state.view) load(state.view.selection, "replace", true);
  });
  window.setInterval(() => {
    if (!document.hidden && state.view) load(state.view.selection, "replace", true);
  }, REFRESH_INTERVAL_MS);

  async function load(selection, historyMode, background = false) {
    const serial = ++state.requestSerial;
    if (!state.view && !background) renderLoading();
    try {
      const query = new URLSearchParams();
      if (selection.month) query.set("month", selection.month);
      if (selection.cohort) query.set("cohort", selection.cohort);
      if (selection.selected_date) query.set("selected_date", selection.selected_date);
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

  function queryFromURL() {
    const query = new URLSearchParams(window.location.search);
    return {
      month: query.get("month") || "",
      cohort: query.get("cohort") || "",
      selected_date: query.get("selected_date") || "",
    };
  }

  function syncURL(selection, mode) {
    const query = new URLSearchParams({
      month: selection.month,
      cohort: selection.cohort,
    });
    if (selection.selected_date) query.set("selected_date", selection.selected_date);
    const url = `${window.location.pathname}?${query}`;
    if (mode === "push" && url !== `${window.location.pathname}${window.location.search}`) {
      window.history.pushState(null, "", url);
    } else {
      window.history.replaceState(null, "", url);
    }
  }

  function renderLoading() {
    app.innerHTML = `
      <main class="loading-state">
        <section class="state-card">
          <h1>Загрузка истории</h1>
          <p>Читаем наблюдения и собираем профиль загруженности.</p>
        </section>
      </main>`;
  }

  function renderFatal(message) {
    app.innerHTML = `
      <main class="error-state">
        <section class="state-card">
          <h1>Dashboard недоступен</h1>
          <p>${escapeHTML(message)}</p>
          <button class="retry-button" type="button">Повторить</button>
        </section>
      </main>`;
    app.querySelector(".retry-button")?.addEventListener("click", () => load(queryFromURL(), "replace"));
  }

  function renderDashboard(view) {
    const noData = !view.selection.selected_date;
    app.innerHTML = `
      <main class="dashboard-shell">
        ${renderHeader(view)}
        ${
          noData
            ? renderNoData()
            : `<div class="lab-layout">
                ${renderFilterRail(view)}
                <div class="main-grid">
                  ${renderOverviewPanel(view)}
                  <div class="lower-grid">
                    ${renderCalendarPanel(view)}
                    ${renderSelectedPanel(view)}
                  </div>
                </div>
              </div>`
        }
        ${renderStatusBar(view)}
      </main>
      <div class="tooltip" role="tooltip" aria-hidden="true"></div>`;

    if (noData) return;
    wireControls(view);
    drawOverview(view);
    drawSelectedDay(view);
  }

  function renderHeader(view) {
    const current = view.current;
    const instrumentClass = current.freshness === "fresh" ? "" : ` is-${current.freshness}`;
    const value = current.people_count == null ? "—" : formatInteger(current.people_count);
    const observed = current.observed_at_utc ? formatObservationTime(current.observed_at_utc) : "нет данных";
    const freshness = current.freshness === "fresh" ? observed : current.freshness === "stale" ? `устарело · ${observed}` : observed;
    return `
      <header class="app-header">
        <div class="identity">
          <span class="identity-mark" aria-hidden="true">OCT</span>
          <div class="identity-copy">
            <strong>Загруженность бассейна</strong>
            <span>GOS Suchy Las / BASEN / ${escapeHTML(view.time_zone)}</span>
          </div>
        </div>
        <aside class="current-instrument${instrumentClass}" aria-label="Сейчас: ${value} человек; ${escapeHTML(freshness)}">
          <span class="current-label">Сейчас</span>
          <strong class="current-value">${value}</strong>
          <span class="current-note">${escapeHTML(freshness)}</span>
        </aside>
      </header>`;
  }

  function renderNoData() {
    return `
      <section class="no-data-state">
        <div class="state-card">
          <h1>Истории пока недостаточно</h1>
          <p>Dashboard появится после первого сохранённого occupancy count. Polls без BASEN не превращаются в ноль.</p>
        </div>
      </section>`;
  }

  function renderFilterRail(view) {
    const groupButtons = COHORTS.filter((cohort) => cohort.group === "group").map((cohort) => filterButton(cohort, view.selection.cohort)).join("");
    const dayButtons = COHORTS.filter((cohort) => cohort.group === "day").map((cohort) => filterButton(cohort, view.selection.cohort)).join("");
    return `
      <aside class="filter-rail" aria-label="Фильтры сравнения">
        <span class="rail-label">Фильтры</span>
        <div class="filter-rail-content">
          <div class="filter-group">
            <span class="control-label">Тип дня</span>
            <div class="chip-grid">${groupButtons}</div>
          </div>
          <div class="filter-group">
            <span class="control-label">День недели</span>
            <div class="chip-grid">${dayButtons}</div>
          </div>
          <div class="filter-summary">
            <span>${escapeHTML(cohortLabel(view.selection.cohort))}</span>
            <span>${view.cohort_day_count} ${pluralDays(view.cohort_day_count)}</span>
            <span>предыдущие 56 дней</span>
          </div>
        </div>
      </aside>`;
  }

  function filterButton(cohort, active) {
    return `<button class="filter-chip${cohort.value === active ? " is-active" : ""}" type="button" data-cohort="${cohort.value}" aria-pressed="${cohort.value === active}">${cohort.label}</button>`;
  }

  function renderOverviewPanel(view) {
    return `
      <section class="panel overview-panel">
        <header class="panel-header">
          <div>
            <span class="panel-kicker">Сравнение / ${escapeHTML(cohortLabel(view.selection.cohort))}</span>
            <h1>Типичная загрузка</h1>
          </div>
          <div class="legend" aria-label="Легенда">
            <span><i class="band-80"></i>80%</span>
            <span><i class="band-50"></i>50%</span>
            <span><i class="median"></i>Медиана</span>
            <span><i class="selected"></i>${escapeHTML(formatDateShort(view.selection.selected_date))}</span>
          </div>
        </header>
        <div id="overview-chart" class="chart"></div>
      </section>`;
  }

  function renderCalendarPanel(view) {
    const firstIndex = monthNumber(view.available.first_month);
    const lastIndex = monthNumber(view.available.last_month);
    const currentIndex = monthNumber(view.selection.month);
    const position = firstIndex == null || currentIndex == null ? "—" : `${currentIndex - firstIndex + 1} / ${lastIndex - firstIndex + 1}`;
    const firstCalendarDay = view.calendar[0];
    const blanks = firstCalendarDay ? `<span aria-hidden="true"></span>`.repeat(WEEKDAY_INDEX[firstCalendarDay.weekday] || 0) : "";
    const days = view.calendar.map((day) => renderCalendarDay(day, view)).join("");
    const scale = view.calendar_scale.maximum_mean_people;
    return `
      <section class="panel calendar-panel">
        <header class="panel-header calendar-toolbar">
          <div>
            <span class="panel-kicker">Календарь</span>
            <h2>${escapeHTML(formatMonth(view.selection.month))}</h2>
          </div>
          <div class="month-navigation">
            <button class="month-button" type="button" data-month-delta="-1" aria-label="Предыдущий месяц" ${currentIndex <= firstIndex ? "disabled" : ""}>←</button>
            <span class="month-position">${position}</span>
            <button class="month-button" type="button" data-month-delta="1" aria-label="Следующий месяц" ${currentIndex >= lastIndex ? "disabled" : ""}>→</button>
          </div>
        </header>
        <div class="weekdays" aria-hidden="true"><span>Pn</span><span>Wt</span><span>Śr</span><span>Cz</span><span>Pt</span><span>So</span><span>Nd</span></div>
        <div class="calendar-grid">${blanks}${days}</div>
        <div class="calendar-legend">
          <span>0</span><span class="calendar-gradient"></span><span>${scale == null ? "нет полных дней" : `≈ ${formatDecimal(scale)}`}</span>
        </div>
      </section>`;
  }

  function renderCalendarDay(day, view) {
    const selected = day.date === view.selection.selected_date;
    const classes = ["calendar-day"];
    if (selected) classes.push("is-selected");
    if (!day.has_data) classes.push("is-empty");
    else if (!day.selectable) classes.push("is-outside");
    if (day.has_data && !day.complete) classes.push("is-partial");
    if (day.color_intensity != null && day.color_intensity > 0.56) classes.push("is-strong-color");
    const style = day.color_intensity == null ? "" : ` style="--day-color:${calendarColor(day.color_intensity)}"`;
    const dateNumber = Number(day.date.slice(-2));
    const reading = day.mean_people == null ? "" : day.complete ? `Ø ${formatDecimal(day.mean_people)}` : `${Math.round(day.poll_coverage * 100)}%`;
    const description = !day.has_data
      ? `${formatDateLong(day.date)}: нет occupancy count`
      : day.complete
        ? `${formatDateLong(day.date)}: средняя загрузка ${formatDecimal(day.mean_people)}, покрытие ${Math.round(day.poll_coverage * 100)}%`
        : `${formatDateLong(day.date)}: неполный день, покрытие ${Math.round(day.poll_coverage * 100)}%`;
    return `
      <button class="${classes.join(" ")}" type="button" data-date="${day.date}" ${day.selectable ? "" : "disabled"} aria-label="${escapeHTML(description)}" aria-pressed="${selected}"${style}>
        <span class="calendar-day-number">${dateNumber}</span>
        <span class="calendar-day-reading">${reading}</span>
      </button>`;
  }

  function renderSelectedPanel(view) {
    return `
      <section class="panel selected-panel">
        <header class="panel-header">
          <div>
            <span class="panel-kicker">Наблюдения / исходный ритм</span>
            <h2>${escapeHTML(formatDateLong(view.selection.selected_date))}</h2>
          </div>
        </header>
        <div id="selected-chart" class="chart"></div>
      </section>`;
  }

  function renderStatusBar(view) {
    return `
      <footer class="status-bar">
        <span>Сформировано ${escapeHTML(formatObservationTime(view.generated_at_utc))} · SQLite / read-only</span>
        <span class="refresh-state${state.refreshFailed ? " is-error" : ""}">${state.refreshFailed ? "Обновление не удалось · показаны последние данные" : "Автообновление раз в минуту"}</span>
      </footer>`;
  }

  function updateRefreshState() {
    const element = document.querySelector(".refresh-state");
    if (!element) return;
    element.classList.toggle("is-error", state.refreshFailed);
    element.textContent = state.refreshFailed ? "Обновление не удалось · показаны последние данные" : "Автообновление раз в минуту";
  }

  function wireControls(view) {
    document.querySelectorAll("[data-cohort]").forEach((button) => {
      button.addEventListener("click", () => {
        load({ month: view.selection.month, cohort: button.dataset.cohort, selected_date: "" }, "push");
      });
    });
    document.querySelectorAll("[data-date]:not(:disabled)").forEach((button) => {
      button.addEventListener("click", () => {
        load({ month: view.selection.month, cohort: view.selection.cohort, selected_date: button.dataset.date }, "push");
      });
    });
    document.querySelectorAll("[data-month-delta]:not(:disabled)").forEach((button) => {
      button.addEventListener("click", () => {
        load({ month: shiftMonth(view.selection.month, Number(button.dataset.monthDelta)), cohort: view.selection.cohort, selected_date: "" }, "push");
      });
    });
  }

  function drawOverview(view) {
    const chart = createChart("#overview-chart", view, 330, 1080, "Медиана и интервалы загрузки с выбранным днём");
    if (!chart) return;
    const { svg, x, y, width, height, margin } = chart;
    const aggregate = view.aggregate;
    const area80 = d3.area()
      .defined((point) => point.p10 != null && point.p90 != null)
      .x((point) => x(point.minute_of_day))
      .y0((point) => y(point.p10))
      .y1((point) => y(point.p90))
      .curve(d3.curveMonotoneX);
    const area50 = d3.area()
      .defined((point) => point.p25 != null && point.p75 != null)
      .x((point) => x(point.minute_of_day))
      .y0((point) => y(point.p25))
      .y1((point) => y(point.p75))
      .curve(d3.curveMonotoneX);
    const medianLine = d3.line()
      .x((point) => x(point.minute_of_day))
      .y((point) => y(point.median))
      .curve(d3.curveMonotoneX);

    if (aggregate.length) {
      svg.append("path").datum(aggregate).attr("d", area80).attr("fill", "var(--accent-80)");
      svg.append("path").datum(aggregate).attr("d", area50).attr("fill", "var(--accent-50)");
      svg.append("path").datum(aggregate).attr("d", medianLine).attr("fill", "none").attr("stroke", "var(--accent)").attr("stroke-width", 2.7);
    }
    drawSelectedSegments(svg, view.selected_day, x, y, height - margin.bottom, false);
    if (!aggregate.length && !view.selected_day.some((point) => point.people_count != null)) {
      drawEmptyChart(svg, width, height, "Нет данных для выбранного состояния");
      return;
    }
    wireOverviewTooltip(svg, view, x, y, width, height, margin);
  }

  function drawSelectedDay(view) {
    const chart = createChart("#selected-chart", view, 300, 680, `Наблюдения за ${formatDateLong(view.selection.selected_date)}`);
    if (!chart) return;
    const { svg, x, y, width, height, margin } = chart;
    const valid = view.selected_day.filter((point) => point.people_count != null);
    if (!valid.length) {
      drawEmptyChart(svg, width, height, "В этот день нет occupancy count");
      return;
    }
    drawSelectedSegments(svg, view.selected_day, x, y, height - margin.bottom, true);
    wireSelectedTooltip(svg, view, x, y, width, height, margin);
  }

  function createChart(selector, view, height, width, label) {
    const container = d3.select(selector);
    if (container.empty()) return null;
    const margin = { top: 17, right: 24, bottom: 40, left: 46 };
    const x = d3.scaleLinear().domain([view.chart.start_minute, view.chart.end_minute]).range([margin.left, width - margin.right]);
    const y = d3.scaleLinear().domain([0, view.chart.y_maximum]).nice().range([height - margin.bottom, margin.top]);
    const svg = container.append("svg").attr("viewBox", `0 0 ${width} ${height}`).attr("role", "img").attr("aria-label", label);
    y.ticks(4).forEach((tick) => {
      svg.append("line").attr("class", "grid-line").attr("x1", margin.left).attr("x2", width - margin.right).attr("y1", y(tick)).attr("y2", y(tick));
    });
    const tickStep = view.chart.end_minute - view.chart.start_minute > 8 * 60 ? 120 : 60;
    const firstTick = Math.ceil(view.chart.start_minute / tickStep) * tickStep;
    const tickValues = d3.range(firstTick, view.chart.end_minute + 1, tickStep);
    svg.append("g").attr("class", "axis").attr("transform", `translate(0,${height - margin.bottom})`).call(d3.axisBottom(x).tickValues(tickValues).tickFormat(formatMinute).tickSize(0));
    svg.append("g").attr("class", "axis").attr("transform", `translate(${margin.left},0)`).call(d3.axisLeft(y).ticks(4).tickSize(0));
    return { svg, x, y, width, height, margin };
  }

  function drawSelectedSegments(svg, points, x, y, baseline, fillArea) {
    const line = d3.line().x((point) => x(point.minute_of_day)).y((point) => y(point.people_count)).curve(d3.curveMonotoneX);
    const area = d3.area().x((point) => x(point.minute_of_day)).y0(baseline).y1((point) => y(point.people_count)).curve(d3.curveMonotoneX);
    segments(points).forEach((segment) => {
      if (fillArea) svg.append("path").datum(segment).attr("d", area).attr("fill", "var(--selected-fill)");
      svg.append("path").datum(segment).attr("d", line).attr("fill", "none").attr("stroke", "var(--selected)").attr("stroke-width", fillArea ? 2.8 : 2.3).attr("stroke-linecap", "round");
    });
  }

  function segments(points) {
    const result = [];
    let current = [];
    points.forEach((point) => {
      if (point.people_count == null) {
        if (current.length) result.push(current);
        current = [];
        return;
      }
      if (point.break_before && current.length) {
        result.push(current);
        current = [];
      }
      current.push(point);
    });
    if (current.length) result.push(current);
    return result;
  }

  function wireOverviewTooltip(svg, view, x, y, width, height, margin) {
    const tooltip = document.querySelector(".tooltip");
    const focus = svg.append("g").style("display", "none");
    focus.append("line").attr("class", "focus-line").attr("y1", margin.top).attr("y2", height - margin.bottom);
    focus.append("circle").attr("class", "focus-dot").attr("r", 4);
    let keyboardMinute = Math.round((view.chart.start_minute + view.chart.end_minute) / 2 / 15) * 15;
    const showAt = (minute, clientX, clientY) => {
      const aggregate = nearest(view.aggregate, minute, () => true);
      const selected = nearest(view.selected_day, minute, (point) => point.people_count != null);
      const focusValue = aggregate?.median ?? selected?.people_count;
      if (focusValue == null) return;
      const focusMinute = aggregate?.minute_of_day ?? selected.minute_of_day;
      focus.style("display", null).attr("transform", `translate(${x(focusMinute)},0)`);
      focus.select("circle").attr("cy", y(focusValue));
      const lines = [];
      if (aggregate) {
        lines.push(`<strong>${formatMinute(aggregate.minute_of_day)} · медиана ${formatDecimal(aggregate.median)}</strong>`);
        if (aggregate.p25 != null) lines.push(`50%: ${formatDecimal(aggregate.p25)}–${formatDecimal(aggregate.p75)}`);
        if (aggregate.p10 != null) lines.push(`80%: ${formatDecimal(aggregate.p10)}–${formatDecimal(aggregate.p90)}`);
        lines.push(`Дней в бакете: ${aggregate.contributing_days}`);
      }
      if (selected) lines.push(`Выбранный день: ${formatInteger(selected.people_count)}`);
      showTooltip(tooltip, clientX, clientY, lines.join("<br>"));
    };
    const overlay = svg.append("rect")
      .attr("x", margin.left)
      .attr("y", margin.top)
      .attr("width", width - margin.left - margin.right)
      .attr("height", height - margin.top - margin.bottom)
      .attr("fill", "transparent")
      .attr("tabindex", 0)
      .attr("role", "graphics-symbol")
      .attr("aria-label", "Интерактивный график. Используйте стрелки влево и вправо для просмотра значений.");
    overlay.on("mousemove", (event) => {
      const [pointerX] = d3.pointer(event);
      showAt(x.invert(pointerX), event.clientX, event.clientY);
    }).on("mouseleave", () => hideTooltip(tooltip, focus));
    overlay.on("focus", (event) => {
      const bounds = event.currentTarget.getBoundingClientRect();
      showAt(keyboardMinute, bounds.left + bounds.width / 2, bounds.top + bounds.height / 2);
    }).on("blur", () => hideTooltip(tooltip, focus));
    overlay.on("keydown", (event) => {
      if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
      event.preventDefault();
      keyboardMinute = Math.max(view.chart.start_minute, Math.min(view.chart.end_minute, keyboardMinute + (event.key === "ArrowRight" ? 15 : -15)));
      const bounds = event.currentTarget.getBoundingClientRect();
      showAt(keyboardMinute, bounds.left + bounds.width * ((keyboardMinute - view.chart.start_minute) / Math.max(1, view.chart.end_minute - view.chart.start_minute)), bounds.top + bounds.height / 2);
    });
  }

  function wireSelectedTooltip(svg, view, x, y, width, height, margin) {
    const tooltip = document.querySelector(".tooltip");
    const focus = svg.append("g").style("display", "none");
    focus.append("line").attr("class", "focus-line").attr("y1", margin.top).attr("y2", height - margin.bottom);
    focus.append("circle").attr("class", "focus-dot").attr("r", 4).style("fill", "var(--selected)");
    const overlay = svg.append("rect")
      .attr("x", margin.left)
      .attr("y", margin.top)
      .attr("width", width - margin.left - margin.right)
      .attr("height", height - margin.top - margin.bottom)
      .attr("fill", "transparent")
      .attr("tabindex", 0)
      .attr("role", "graphics-symbol")
      .attr("aria-label", "Наблюдения выбранного дня");
    const showAt = (minute, clientX, clientY) => {
      const point = nearest(view.selected_day, minute, (candidate) => candidate.people_count != null);
      if (!point) return;
      focus.style("display", null).attr("transform", `translate(${x(point.minute_of_day)},0)`);
      focus.select("circle").attr("cy", y(point.people_count));
      showTooltip(tooltip, clientX, clientY, `<strong>${formatMinute(point.minute_of_day)} · ${formatInteger(point.people_count)} человек</strong>${formatObservationTime(point.observed_at_utc)}<br>${outcomeLabel(point.outcome)}`);
    };
    overlay.on("mousemove", (event) => {
      const [pointerX] = d3.pointer(event);
      showAt(x.invert(pointerX), event.clientX, event.clientY);
    }).on("mouseleave", () => hideTooltip(tooltip, focus));
    overlay.on("focus", (event) => {
      const bounds = event.currentTarget.getBoundingClientRect();
      showAt((view.chart.start_minute + view.chart.end_minute) / 2, bounds.left + bounds.width / 2, bounds.top + bounds.height / 2);
    }).on("blur", () => hideTooltip(tooltip, focus));
  }

  function showTooltip(tooltip, clientX, clientY, html) {
    tooltip.innerHTML = html;
    tooltip.style.left = `${clientX}px`;
    tooltip.style.top = `${clientY}px`;
    tooltip.classList.add("is-visible");
    tooltip.setAttribute("aria-hidden", "false");
  }

  function hideTooltip(tooltip, focus) {
    tooltip.classList.remove("is-visible");
    tooltip.setAttribute("aria-hidden", "true");
    focus.style("display", "none");
  }

  function drawEmptyChart(svg, width, height, label) {
    svg.append("text").attr("class", "empty-chart-label").attr("x", width / 2).attr("y", height / 2).attr("text-anchor", "middle").text(label);
  }

  function nearest(points, minute, predicate) {
    let result = null;
    let distance = Infinity;
    points.forEach((point) => {
      if (!predicate(point)) return;
      const pointMinute = point.minute_of_day;
      const candidateDistance = Math.abs(pointMinute - minute);
      if (candidateDistance < distance) {
        result = point;
        distance = candidateDistance;
      }
    });
    return result;
  }

  function calendarColor(intensity) {
    return d3.interpolateRgb("#f2f5fb", "#1769ff")(Math.max(0, Math.min(1, intensity)));
  }

  function cohortLabel(value) {
    return COHORTS.find((cohort) => cohort.value === value)?.label || value;
  }

  function outcomeLabel(value) {
    return {
      ok: "Наблюдение получено",
      missing_group: "Группа BASEN отсутствовала",
      http_error: "Ошибка HTTP",
      parse_error: "Ошибка ответа",
      timeout: "Тайм-аут",
    }[value] || "Неизвестный исход";
  }

  function formatInteger(value) {
    return new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 0 }).format(value);
  }

  function formatDecimal(value) {
    return new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 1 }).format(value);
  }

  function formatObservationTime(value) {
    return new Intl.DateTimeFormat("pl-PL", {
      timeZone: TIME_ZONE,
      day: "2-digit",
      month: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
    }).format(new Date(value));
  }

  function formatMonth(value) {
    const [year, month] = value.split("-").map(Number);
    return new Intl.DateTimeFormat("pl-PL", { month: "long", year: "numeric", timeZone: TIME_ZONE }).format(new Date(Date.UTC(year, month - 1, 15, 12)));
  }

  function formatDateLong(value) {
    const [year, month, day] = value.split("-").map(Number);
    return new Intl.DateTimeFormat("pl-PL", { weekday: "long", day: "numeric", month: "long", year: "numeric", timeZone: TIME_ZONE }).format(new Date(Date.UTC(year, month - 1, day, 12)));
  }

  function formatDateShort(value) {
    const [year, month, day] = value.split("-").map(Number);
    return new Intl.DateTimeFormat("pl-PL", { day: "2-digit", month: "2-digit", timeZone: TIME_ZONE }).format(new Date(Date.UTC(year, month - 1, day, 12)));
  }

  function formatMinute(value) {
    const minute = Math.round(value);
    return `${String(Math.floor(minute / 60) % 24).padStart(2, "0")}:${String(minute % 60).padStart(2, "0")}`;
  }

  function pluralDays(value) {
    const lastTwo = value % 100;
    const last = value % 10;
    if (lastTwo >= 11 && lastTwo <= 14) return "дней";
    if (last === 1) return "день";
    if (last >= 2 && last <= 4) return "дня";
    return "дней";
  }

  function monthNumber(value) {
    if (!value) return null;
    const [year, month] = value.split("-").map(Number);
    return year * 12 + month - 1;
  }

  function shiftMonth(value, delta) {
    const [year, month] = value.split("-").map(Number);
    const date = new Date(Date.UTC(year, month - 1 + delta, 1));
    return `${date.getUTCFullYear()}-${String(date.getUTCMonth() + 1).padStart(2, "0")}`;
  }

  function escapeHTML(value) {
    return String(value)
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;")
      .replaceAll("'", "&#039;");
  }
})();
