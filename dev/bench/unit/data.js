/* The existing Pages renderer reads window.BENCHMARK_DATA immediately after this script. */
(() => {
  const cohorts = {"084ab5c6d5bc7a40b31abb690a650dbed507d89a0249130f823e6dd7e39feed2":"Intel(R) Xeon(R) 6973P-C · linux/amd64 · ubuntu24 · go1.26.0 · 4 CPUs, GOMAXPROCS=4 · cgo=0; goamd64=v1; goflags=; goexperiment=; benchtime=500ms; timeout=55m; benchmem=true; count=1 · epoch 1 [084ab5c6d5]","2848b1acd880f0d7a57df7de451928d7f7c7b193161cb9ef7050783d83eda113":"AMD EPYC 7763 64-Core Processor · linux/amd64 · ubuntu24 · go1.26.0 · 4 CPUs, GOMAXPROCS=4 · cgo=0; goamd64=v1; goflags=; goexperiment=; benchtime=500ms; timeout=55m; benchmem=true; count=1 · epoch 1 [2848b1acd8]","2bbf04610b223604b868934137f595a6e3a96161286c8759f9a0cad4e2bfcb25":"AMD EPYC 9V74 80-Core Processor · linux/amd64 · ubuntu24 · go1.26.0 · 4 CPUs, GOMAXPROCS=4 · cgo=0; goamd64=v1; goflags=; goexperiment=; benchtime=500ms; timeout=55m; benchmem=true; count=1 · epoch 1 [2bbf04610b]","5bf7ae94419f08c6effa07fc8f10e5a42721290246c5b20868b8b99b7b584a19":"Intel(R) Xeon(R) Platinum 8370C CPU @ 2.80GHz · linux/amd64 · ubuntu24 · go1.26.0 · 4 CPUs, GOMAXPROCS=4 · cgo=0; goamd64=v1; goflags=; goexperiment=; benchtime=500ms; timeout=55m; benchmem=true; count=1 · epoch 1 [5bf7ae9441]","8a3f82ed51fc5a61c84b35f46f05f4610ca86aaab6c8f25c1d910b888552e734":"Intel(R) Xeon(R) 6975P-C · linux/amd64 · ubuntu24 · go1.26.0 · 4 CPUs, GOMAXPROCS=4 · cgo=0; goamd64=v1; goflags=; goexperiment=; benchtime=500ms; timeout=55m; benchmem=true; count=1 · epoch 1 [8a3f82ed51]","a83450641c829fb15a89f74bb7ace146911f426b7404392fbe55404e1fa412aa":"AMD EPYC 9V45 96-Core Processor · linux/amd64 · ubuntu24 · go1.26.0 · 4 CPUs, GOMAXPROCS=4 · cgo=0; goamd64=v1; goflags=; goexperiment=; benchtime=500ms; timeout=55m; benchmem=true; count=1 · epoch 1 [a83450641c]","e0f62f820fc413b1081103c10c008c7428e2db3aa5d88661ff494d3a0faf0a8d":"INTEL(R) XEON(R) PLATINUM 8573C · linux/amd64 · ubuntu24 · go1.26.0 · 4 CPUs, GOMAXPROCS=4 · cgo=0; goamd64=v1; goflags=; goexperiment=; benchtime=500ms; timeout=55m; benchmem=true; count=1 · epoch 1 [e0f62f820f]","legacy":"Legacy history (environment unverified)"};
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
