/* The existing Pages renderer reads window.BENCHMARK_DATA immediately after this script. */
(() => {
  const cohorts = /* COHORTS */ {};
  const ids = Object.keys(cohorts).sort();
  const requested = new URL(location.href).searchParams.get("cohort");
  const selected = ids.includes(requested) ? requested : ids.find(id => id !== "legacy") || "legacy";
  const label = document.createElement("label");
  label.textContent = "Benchmark environment ";
  const select = document.createElement("select");
  for (const id of ids) {
    const option = document.createElement("option");
    option.value = id;
    option.textContent = cohorts[id];
    option.selected = id === selected;
    select.append(option);
  }
  select.onchange = () => {
    const target = new URL(location.href);
    target.searchParams.set("cohort", select.value);
    location.assign(target);
  };
  label.append(select);
  document.getElementById("header").append(label);
  if (/^(?:[a-f0-9]{64}|legacy)$/.test(selected)) {
    document.write('<script src="cohorts/' + selected + '.js"><\/script>');
  }
})();
