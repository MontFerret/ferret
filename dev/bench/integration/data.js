/* The existing Pages renderer reads window.BENCHMARK_DATA immediately after this script. */
(() => {
  const cohorts = {"0399c32e55c0b50ea842763703ed75fe3dcef903110d4e4615ae3f9ae948b45f":"AMD EPYC 9V45 96-Core Processor · linux/amd64 · ubuntu24 · go1.26.0 · 4 CPUs, GOMAXPROCS=4 · cgo=0; goamd64=v1; goflags=; goexperiment=; benchtime=1s; timeout=55m; benchmem=true; count=1 · epoch 1 [0399c32e55]","2ae3f827df51bf25cf17da043370425b23f2afb216f1cdecdd2a239fa24b7034":"INTEL(R) XEON(R) PLATINUM 8573C · linux/amd64 · ubuntu24 · go1.26.0 · 4 CPUs, GOMAXPROCS=4 · cgo=0; goamd64=v1; goflags=; goexperiment=; benchtime=1s; timeout=55m; benchmem=true; count=1 · epoch 1 [2ae3f827df]","53f920af03569b3ca6060ac6132ac3ee02523799981cbc16e80a79102122f88c":"Intel(R) Xeon(R) 6973P-C · linux/amd64 · ubuntu24 · go1.26.0 · 4 CPUs, GOMAXPROCS=4 · cgo=0; goamd64=v1; goflags=; goexperiment=; benchtime=1s; timeout=55m; benchmem=true; count=1 · epoch 1 [53f920af03]","59d0b54ca48199487693aae6b4f42abdce37b8783c623be1d1ae9871719d2b22":"AMD EPYC 9V74 80-Core Processor · linux/amd64 · ubuntu24 · go1.26.0 · 4 CPUs, GOMAXPROCS=4 · cgo=0; goamd64=v1; goflags=; goexperiment=; benchtime=1s; timeout=55m; benchmem=true; count=1 · epoch 1 [59d0b54ca4]","79b5d22fb701419dc5ad65a97e8cbe5fd323f9deff933777243b8ce74ba179a7":"Intel(R) Xeon(R) Platinum 8370C CPU @ 2.80GHz · linux/amd64 · ubuntu24 · go1.26.0 · 4 CPUs, GOMAXPROCS=4 · cgo=0; goamd64=v1; goflags=; goexperiment=; benchtime=1s; timeout=55m; benchmem=true; count=1 · epoch 1 [79b5d22fb7]","a39476231d1b7279ca16fd87b82b2aa82cbec61097f78935b6fff90f7b7ce947":"AMD EPYC 7763 64-Core Processor · linux/amd64 · ubuntu24 · go1.26.0 · 4 CPUs, GOMAXPROCS=4 · cgo=0; goamd64=v1; goflags=; goexperiment=; benchtime=1s; timeout=55m; benchmem=true; count=1 · epoch 1 [a39476231d]","ace8f4b9d78dc1d3fe8b5d0c90664bf80ad5b8689251f17e31df34ec25896c48":"Intel(R) Xeon(R) 6975P-C · linux/amd64 · ubuntu24 · go1.26.0 · 4 CPUs, GOMAXPROCS=4 · cgo=0; goamd64=v1; goflags=; goexperiment=; benchtime=1s; timeout=55m; benchmem=true; count=1 · epoch 1 [ace8f4b9d7]","legacy":"Legacy history (environment unverified)"};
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
