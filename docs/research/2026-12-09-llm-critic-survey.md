# LLM-as-critic and LLM-as-judge: a survey to test the planned grading design

Date of survey: 2026-12-09. Method: web search plus fetches of primary sources. Where I only saw a search snippet and did not open the page, I say "snippet only". Where I could not confirm a claim, I say "unverified". Numbers are quoted from the sources, not recomputed.

The planned design, in short: each criterion is a binary pass/fail/unknown question with a pass anchor and a fail anchor. The grader is a model that did not write the text. It must quote the passage it relied on. Results are stored with a content hash. The score is the weighted share of contract items met, shown with the fixes that would raise it.

---

## 1. One-page summary

1. **Binary verdicts are the best-supported choice for this use.** Practitioners (Husain, Yan) and one vendor test (Arize) find binary labels more stable than 1-5 or 1-10 scores. Academic evidence is thinner, but it points the same way. Sources: https://hamel.dev/blog/posts/evals-faq/index.html, https://eugeneyan.com/writing/llm-evaluators/, https://arize.com/blog/testing-binary-vs-score-llm-evals-on-the-latest-models/
2. **Yes/no checklists beat holistic scoring in published tests.** TICK raised exact agreement with human preferences from 46.4% to 52.2%. CheckEval reports higher agreement between evaluator models. Sources: https://arxiv.org/abs/2410.03608, https://arxiv.org/abs/2403.18771
3. **A judge validated only by "percent agreement" can be useless.** Use true-positive and true-negative rates, or a chance-corrected metric. Husain's example: a judge that always says "pass" gets 95% agreement when 5% of items fail. Source: https://hamel.dev/blog/posts/llm-judge/
4. **Same-run repeatability is poor, even for good judges.** In a three-run test, none of three open models reached Krippendorff's alpha 0.8 on MT-Bench. A majority vote over three runs raised accuracy. Setting temperature to 0 did not help agreement with humans. Source: https://arxiv.org/html/2510.27106
5. **Changing the judge model moves scores, and few teams plan for it.** Sources recommend pinning the model, logging prompt and rubric versions, and re-running a human-labelled set after every change. Sources: https://arxiv.org/pdf/2611.20608 (snippet only), https://tianpan.co/blog/2026-04-23-llm-judge-drift-evaluator-upgrade-phantom-regression (blog)
6. **Quote-first prompting is recommended by Anthropic for long documents, and a quote can be checked mechanically.** I found no controlled study that measures how much "must quote" improves judge accuracy. This is the largest gap in the evidence. Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/long-context-tips, https://platform.claude.com/docs/en/build-with-claude/citations
7. **A single weighted score is the most criticised part of the design.** Husain's FAQ discourages weighted composites and prefers a "pass all" rate with drill-down. Critics say averages hide tail risk. Your "always show the fixes" rule is the right mitigation. Sources: https://hamel.dev/blog/posts/evals-faq/index.html, https://tianpan.co/blog/2026-06-03-the-eval-rubric-that-weighted-tone-next-to-correctness-and-quietly-selected-against-being-right (opinion)
8. **Judging long documents is barely studied.** A 2026 benchmark says most judge benchmarks use outputs of a few hundred tokens. Grade one criterion at a time and give the judge only the relevant section where you can. Source: https://arxiv.org/html/2606.01629v1 (snippet only)

---

## 2. Findings by question

### Q1. Verdict shape: binary, Likert, pairwise, anchored rubric

What the sources say:

- **MT-Bench / Chatbot Arena (Zheng et al., 2023).** GPT-4 agreed with human experts 85% of the time on pairwise votes when ties were excluded. Human-human agreement was 81% on the same setup. With ties counted, GPT-4 single-answer grading agreed 66% and human-human 63%. This shows that "agreement with humans" depends heavily on how ties are treated. Source: https://arxiv.org/html/2306.05685v4
- **G-Eval (Liu et al., 2023).** Uses a rubric, auto-generated reasoning steps, and a form-filling score on a scale. Reported Spearman 0.514 with humans on summarisation with GPT-4. The authors warn that LLM evaluators may favour LLM-written text. Source: https://arxiv.org/abs/2303.16634
- **Prometheus (Kim et al., 2024).** A 13B model trained to grade 1-5 against a rubric and a reference answer. Reported Pearson 0.897 with humans on hand-written rubrics (GPT-4: 0.882). The reference answer matters most: Yan reports that removing it caused the largest drop. This is the authors' own human study; I found no independent replication. Sources: https://arxiv.org/abs/2310.08491, https://github.com/kaistAI/Prometheus, https://eugeneyan.com/writing/llm-evaluators/
- **Husain.** Recommends binary pass/fail with a written critique, not 1-5 scales. Reason: adjacent points (3 vs 4) are subjective and raters drift to the middle. Sources: https://hamel.dev/blog/posts/evals-faq/index.html, https://hamel.dev/blog/posts/llm-judge/
- **Yan.** Pairwise is more stable than direct scoring for subjective criteria (tone). Direct scoring suits objective checks (is it faithful to the context: yes or no). He asks evaluators for binary output "where possible". Counter-evidence he cites: a 2025 paper found pointwise slightly better than basic binary pairwise for strong models at a fixed budget. Sources: https://eugeneyan.com/writing/llm-evaluators/, https://eugeneyan.com/writing/product-evals/, https://arxiv.org/html/2501.00560v1 (snippet only)
- **Arize (vendor test).** Numeric scales showed plateaus, jumps and wide spread across runs. Letter grades A-E had lower variance but low resolution. Binary was the most stable. Charts only, no precise figures. Source: https://arize.com/blog/testing-binary-vs-score-llm-evals-on-the-latest-models/
- **Essay scoring.** Trait scores from GPT-4 usually reach quadratic weighted kappa below human raters. One study found comparative judgment beat rubric scoring. Snippet only: https://arxiv.org/html/2407.05733v1
- **Anthropic docs.** Suggest constrained labels ("correct" / "incorrect") or a 1-5 scale, and say to give the grader a way out. Anthropic's agent-eval post says to return "Unknown" when information is insufficient and to grade each dimension with an isolated judge. Sources: https://platform.claude.com/docs/en/test-and-evaluate/develop-tests, https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents

Comparison of verdict shapes:

| Shape | Strength | Weakness | Evidence quality |
|---|---|---|---|
| Binary | Most stable across runs; easy to label; fits TPR/TNR | Loses gradation; needs well-split criteria | Practitioner + one vendor test; few controlled papers |
| Likert 1-5 / 1-10 | Gives a gradient | Middle-value drift; plateaus; low run-to-run stability | Arize, Husain, Yan; G-Eval and Prometheus still use scales and report good correlation |
| Pairwise | Stable for subjective ranking | Needs two texts; not a pass/fail contract; position bias | MT-Bench, Yan; mixed (2025 paper) |
| Anchored rubric (Prometheus style) | Strong with reference answer | Needs reference per item; own-lab results | Prometheus paper |
| Yes/no checklist | Traceable to a criterion; better agreement | Writing good questions takes effort | TICK, CheckEval (own experiments) |

### Q2. Known biases and failure modes

| Bias | What was found | Mitigation recommended | Source |
|---|---|---|---|
| Position | GPT-4 consistent across swapped order only 65% of the time with default prompt; few-shot raised it to 77.5% | Swap order and count only consistent wins; few-shot; "evidence before score" | https://arxiv.org/html/2306.05685v4, https://arxiv.org/pdf/2305.17926v1.pdf (snippet) |
| Verbosity | "Repetitive list" attack fooled Claude-v1 and GPT-3.5 in 91.3% of cases, GPT-4 in 8.7% | Stronger judge; explicit length-neutral instructions (not tested in source) | https://arxiv.org/html/2306.05685v4 |
| Self-preference | GPT-4 win rate for itself about 10% above human; Claude-v1 about 25%. Later work ties it to low perplexity (text familiar to the judge), not to authorship alone | Use a judge from a different family than the writer; panels | https://arxiv.org/html/2306.05685v4, https://arxiv.org/html/2410.21819v1 |
| Leniency | Judges lenient on under-specified answers. In the Shepherd study GPT-4 gave 4.7 where humans gave 2.9 | Reference answers; fail anchors; calibrate on labelled fails | https://arxiv.org/html/2406.12624, https://eugeneyan.com/writing/llm-evaluators/ |
| Prompt sensitivity | Verdicts change under paraphrase; judge sensitivity varied from 0.389 to 0.992 by task across nine judges; model size did not predict it | Test paraphrases of the rubric; freeze the prompt | https://arxiv.org/html/2604.23478 (snippet only) |
| Prompt length and complexity | Judges are sensitive to prompt complexity and length | Keep one criterion per call | https://arxiv.org/html/2406.12624 |
| Non-determinism | Same item, same prompt, different rating across runs | Majority vote over runs; report alpha | https://arxiv.org/html/2510.27106 |
| Narrator framing | Judges change verdicts depending on whose perspective frames the same events | None proven. No direct study on "author's own claims anchor the judge" (unverified) | https://www.cs.unh.edu/~dietz/papers/farzi2026sycophancy.pdf (snippet only) |
| Weak at spans and math | CoT often copied errors from the given answer; reference-guided did best | Reference-guided grading | https://arxiv.org/html/2306.05685v4 |

Note: a 2026 follow-up (arXiv 2604.23178, snippet only) claims position bias is now negligible and style bias dominates. I did not open it. Treat position bias as model-dependent.

### Q3. Evidence requirements: quotes, citations, spans

- **Anthropic long-context guidance.** Ask the model to quote the relevant parts first, then do the task. Anthropic reports this helped recall over long contexts. Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/long-context-tips, https://www.anthropic.com/research/prompting-long-context
- **Citations API.** Cited text is extracted by the API, so the pointers are valid. The docs do not say the claim is correct, only that the pointer exists. Minimum unit is a sentence. Source: https://platform.claude.com/docs/en/build-with-claude/citations
- **Weak point is span finding.** One snippet (arXiv 2606.07130) says LLMs usually pick the right document but struggle to find the exact supporting span. Snippet only, unverified.
- **Judging without ground truth.** Another snippet (arXiv 2604.17114) says judges scoring citation quality without external checks seem to measure plausibility, not verifiability. Snippet only, unverified.
- **TruLens groundedness.** Splits the text into sentences, drops trivial ones, judges each with chain-of-thought reasons, and treats abstentions as grounded. This is claim-level evidence, but the reason is free text, not a checked quote. Source: https://trulens.org/trulens/evaluation/feedback_implementations/stock
- **Does forcing quotes raise accuracy?** I found no controlled study isolating it for document criteria. Unverified.
- **How to verify.** I found no tool that documents string matching of a judge's quote against the source. The Citations API is the nearest (the API extracts the text). A normalised exact-substring check is simple and is my own suggestion, not a surveyed practice.

### Q4. Calibration and trust

| Source | Method | Numbers |
|---|---|---|
| Husain | Expert labels pass/fail with critique; split train/dev/test; report TPR and TNR; test set run once | ~30 examples to start; 100-200 labels per failure mode; 30-50 pass and 30-50 fail in dev and test; few-shot is 10-20% of labels |
| Yan | Use kappa or classification metrics, not only correlation | Kappa 0.41-0.60 "moderate"; Llama-3-8b: 80% agreement but kappa 0.62; human-human kappa 0.97 |
| Judging the Judges (Thakur et al.) | Kappa then Scott's pi vs human labels | GPT-4 Turbo 84, Llama-3 70B 79 (early version), humans 96; judges still differ by up to 5 points |
| Rating Roulette | Krippendorff's alpha across runs and vs humans | Human-human accuracy 0.827 but alpha 0.478 on MT-Bench: accuracy overstates agreement |
| LangSmith | Align Evaluator: alignment score is share matching human labels; human corrections fed back as few-shot (default 5) | https://docs.langchain.com/langsmith/create-few-shot-evaluators |
| OpenAI | Build a grader eval; combine metrics with human judgment; no stated agreement target found. Evals platform being retired (read-only 31 Oct 2026, shutdown 30 Nov 2026, per search result) | https://developers.openai.com/api/docs/guides/evaluation-best-practices |

Sources: https://hamel.dev/blog/posts/llm-judge/, https://hamel.dev/blog/posts/evals-faq/index.html, https://eugeneyan.com/writing/llm-evaluators/, https://arxiv.org/html/2406.12624, https://arxiv.org/html/2510.27106

Drift detection when the model changes:

- Pin the judge model, record model ID, temperature, prompt hash and rubric version per run. Freeze low-agreement criteria. Do not compare scores across a version boundary until recalibrated. Source: https://tianpan.co/blog/2026-04-23-llm-judge-drift-evaluator-upgrade-phantom-regression (blog)
- A 2026 peer-review study reports accept rates fell sharply between paired model versions. Source: https://arxiv.org/pdf/2611.20608 (snippet only)
- Anthropic: automated evals need maintenance "to avoid drift", and "read the transcripts and grades". Source: https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents

### Q5. Reasoning before verdict, panels, debate, voting

| Technique | Finding | Cost | Source |
|---|---|---|---|
| Reasoning before verdict | Anthropic recommends reasoning first, then discarding it. G-Eval uses it. Husain pairs each label with a critique. Yan: CoT helps in several studies and costs latency | Extra output tokens | https://platform.claude.com/docs/en/test-and-evaluate/develop-tests, https://eugeneyan.com/writing/llm-evaluators/ |
| CoT effect on repeatability | Did not improve alpha in Rating Roulette (SummaC). On math grading CoT cut failures 70% to 30%, reference-guided to 15% | Small | https://arxiv.org/html/2510.27106, https://arxiv.org/html/2306.05685v4 |
| CoT can hurt | An ACL 2026 snippet says CoT can hurt some judge setups. Persuasive but wrong reasoning sways judges | | snippet only; unverified |
| Order of reason and label | No controlled study found | | unverified |
| Majority vote over runs | Three runs raised balanced accuracy (e.g. 59.1 to 61.4, 69.8 to 72.3, 79.4 to 80.6) | 3x calls | https://arxiv.org/html/2510.27106 |
| Ragas AspectCritic | Binary verdict; older versions took a majority vote with a strictness setting of 2 to 4 | n calls | https://docs.ragas.io/en/stable/concepts/metrics/available_metrics/aspect_critic/ |
| Panel (PoLL) | Three smaller models from different families beat GPT-4 alone on correlation with humans, about 7x cheaper | 3 small calls | https://arxiv.org/abs/2404.18796 |
| Inspect AI panel | Several grader models, majority vote, votes saved in metadata | n calls | https://inspect.aisi.org.uk/multiple-scorers.html |
| Debate (ChatEval) | Better human alignment than single agent; same-persona agents lose the gain | Multiple rounds | https://arxiv.org/abs/2308.07201 |
| Swap-order | Count wins only if both orders agree | 2x | https://arxiv.org/html/2306.05685v4 |

### Q6. Critics for long documents

| Domain | What is done | What is known | Source |
|---|---|---|---|
| Paper review | GPT-4 writes reviews. Overlap with human reviewers' points: 30.85% (Nature journals), 39.23% (ICLR); two humans overlap 28.6% and 35.3%. 57.4% of 308 researchers found it helpful. Feedback can be generic | Tests usefulness, not correctness | https://arxiv.org/abs/2310.01783 |
| Accept/reject prediction | AI Scientist reviewer: balanced accuracy near 0.65 vs 0.66 humans (human baseline from a different venue). ReviewerToo: 81.8% vs 83.9% on ICLR 2025. Independent check found 9 of 10 rejected | Small, uneven samples; snippets only | https://arxiv.org/pdf/2408.06292, https://arxiv.org/pdf/2510.08867v1, https://arxiv.org/pdf/2502.14297 |
| Essay scoring | Trait-level quadratic weighted kappa often below human raters | Snippets only | https://arxiv.org/html/2407.05733v1 |
| Requirements review | LLM judges each requirement against ISO 29148 traits, explains, and rewrites. One study used a Likert scale and human check of 50 requirements. One snippet reports LLM help can hurt human inspection (arXiv 2608.21298) | Per-requirement, not whole document; figures unverified | https://arxiv.org/abs/2408.10886, https://link.springer.com/article/10.1007/s00766-026-00462-z |
| Prose linting | Vale: deterministic rules in CI. Thoughtworks notes it cannot catch weak reasoning or invented detail. VectorLint: LLM rubric lint for Markdown with 1-4 rubric normalised to 1-10, GitHub Action | Closest peer to your tool; repo URL not confirmed | https://www.thoughtworks.com/radar/tools/vale, https://www.pkgstats.com/pkg:vectorlint, https://dev.to/ayomideonibokun/automate-content-quality-with-vectorlint-github-action-5d4g |
| Code review bots | False positives and noise are the main adoption barrier. Short comments with code snippets are acted on more. Large study: 16 actions, 178 repos, 22,000+ comments | No precision figure for a named product | https://arxiv.org/html/2508.18771v1, https://arxiv.org/html/2505.16339v1 |

Length, sectioning, cross-document consistency:

- The only long-form judging benchmark I found (LongJudgeBench, average candidate about 9,250 tokens) says cross-section consistency is a distinct demand and that a reliability gap exists. Snippet only. https://arxiv.org/html/2606.01629v1
- I found no published system that checks consistency across documents in a library with an LLM. Unverified. Related-document checking looks like open ground.
- Anthropic puts long documents first in the prompt and asks for quotes first. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/long-context-tips

### Q7. Scores and aggregation

| System | Per-criterion result | Aggregation | Source |
|---|---|---|---|
| DeepEval DAG | Binary judgement nodes | Score assigned to each end state by the author; same path gives the same score. Branch decisions are still LLM output | https://www.deepeval.com/docs/metrics-dag |
| G-Eval | Holistic LLM score | LLM-generated; not deterministic per DeepEval | https://arxiv.org/abs/2303.16634 |
| Ragas AspectCritic | 0/1 | Per aspect; no single score | https://docs.ragas.io/en/stable/concepts/metrics/available_metrics/aspect_critic/ |
| TruLens | 0-1 per statement | Mean of sentence scores | https://trulens.org/trulens/evaluation/feedback_implementations/stock |
| promptfoo | Pass or score | Threshold per assertion (0.5 for some); weighted and max-score combos | https://www.promptfoo.dev/docs/configuration/expected-outputs/model-graded |
| Inspect AI | C / P / I letters | Majority of panel; reducers | https://inspect.aisi.org.uk/multiple-scorers.html |
| Anthropic agent evals | Per grader | Binary (all must pass), weighted, or hybrid; build in partial credit | https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents |
| VectorLint | 1-4 | Normalised to 1-10 | https://www.pkgstats.com/pkg:vectorlint |
| Husain | Pass/fail | "Pass all" rate with drill-down; discourages weighted composites | https://hamel.dev/blog/posts/evals-faq/index.html |

Critiques:

- Averaging hides which dimension drives the number; product risk is in the tail (blog opinion): https://tianpan.co/blog/2026-06-03-the-eval-rubric-that-weighted-tone-next-to-correctness-and-quietly-selected-against-being-right
- RIFT rubric failure taxonomy names "Hackable" (top score without real improvement) and "Low Signal" (very different texts get near-equal scores): https://arxiv.org/html/2604.01375 (snippet only)
- A 100% pass rate may mean the checks are too easy: https://hamel.dev/blog/posts/evals-faq/index.html
- Different weights can be set outside the judge and gates placed before the average (blog proposal, untested).

### Q8. Operational patterns

| Pattern | What sources show | Source |
|---|---|---|
| Cache by content | promptfoo has a disk cache on by default. An open-source Rust judge keys its cache on rubric ID, rubric version and input hash. DefenseClaw keys on judge model, direction and input, with a "generation" counter that invalidates everything at once | https://www.promptfoo.dev/docs/configuration/reference, https://docs.rs/crate/assay-core/2.10.0/source/src/judge/mod.rs, https://cisco-ai-defense.github.io/docs/defenseclaw/guardrail/verdict-cache |
| Regrade on model change | Pin and log model, prompt hash, rubric version; recalibrate before comparing | https://tianpan.co/blog/2026-04-23-llm-judge-drift-evaluator-upgrade-phantom-regression |
| Cost | Panels of small models (PoLL, 7x cheaper). Prompt-prefix caching: one vendor reports about 70% of judge prompt tokens cached. Reasoning models cost several times more | https://arxiv.org/abs/2404.18796, https://techcommunity.microsoft.com/blog/azure-ai-foundry-blog/making-evaluations-cost-efficient/4561786, https://arize.com/blog/testing-binary-vs-score-llm-evals-on-the-latest-models/ |
| CI | VectorLint ships a GitHub Action that posts a PR check. Vale runs in CI at Grafana. Husain: keep a set that is "cheap enough to run often" | https://dev.to/ayomideonibokun/automate-content-quality-with-vectorlint-github-action-5d4g, https://grafana.com/docs/writers-toolkit/review/lint-prose.md |
| Human override | LangSmith feeds human corrections back as few-shot examples. Husain: expert labels are the ground truth. I found no tool with a formal appeal and waiver record. Unverified | https://docs.langchain.com/langsmith/create-few-shot-evaluators |
| Record who graded | Inspect stores each panel vote in metadata. Practitioner advice: log model ID, temperature, prompt hash, rubric version | https://inspect.aisi.org.uk/multiple-scorers.html |
| Noise control | Review bots fail on false positives; concise, actionable comments get acted on | https://arxiv.org/html/2508.18771v1 |

### Q9. What these systems have that the plan lacks, and the reverse

Others do this; the plan does not (yet):

1. A labelled validation set with TPR and TNR per criterion, and a frozen test split.
2. A rule for re-running on model, prompt or rubric change (the plan hashes content only).
3. Repeat runs or a panel to handle non-determinism.
4. A written critique with each verdict, used as few-shot material.
5. Grading each criterion in an isolated call.
6. "Pass all" or gate-style reporting alongside any weighted score.
7. Feedback of human corrections into the grader.

The plan does this; few surveyed systems do:

1. Pass and fail anchors written into each criterion (Prometheus has a rubric and reference answer; most CI tools use free-text rubrics).
2. An explicit "unknown" state (Anthropic recommends it; most tools force pass or fail).
3. A mandatory quote (only citation-focused systems do this).
4. A separation rule: the grader did not write the text (supported by self-preference findings; few tools enforce it).
5. Always showing the fixes next to the score (most tools show a number or a pass/fail).
6. Content-hash storage of verdicts, so unchanged documents are not regraded.

---

## 3. Recommendations for the planned design

### Keep

| Item | Why | Source | Confidence |
|---|---|---|---|
| Binary verdict per criterion | Most stable format; easy to label | https://hamel.dev/blog/posts/evals-faq/index.html, https://arize.com/blog/testing-binary-vs-score-llm-evals-on-the-latest-models/ | High for stability; medium for agreement with humans (few controlled papers) |
| "Unknown" as a third state | Reduces forced guesses and invented answers | https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents | Medium |
| Pass and fail anchors | Reference material was the largest factor in Prometheus; leniency is a known failure | https://arxiv.org/abs/2310.08491, https://arxiv.org/html/2406.12624 | Medium |
| Grader differs from the writer | Self-preference is documented (10% to 25% win-rate lift). Use a different model family where possible | https://arxiv.org/html/2306.05685v4, https://arxiv.org/html/2410.21819v1 | High |
| Quote the passage | Anthropic guidance; makes a verdict auditable | https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/long-context-tips | Medium (no accuracy study) |
| Hash-based reuse | Standard pattern | https://docs.rs/crate/assay-core/2.10.0/source/src/judge/mod.rs | High |
| Fixes shown with the score | Directly answers the "single number hides things" critique | https://hamel.dev/blog/posts/evals-faq/index.html | Medium |

### Change

| Change | Reason | Source | Confidence |
|---|---|---|---|
| Add judge model ID, prompt hash and rubric version to the cache key. Add a generation counter | Content hash alone returns stale verdicts after a model or rubric change | https://cisco-ai-defense.github.io/docs/defenseclaw/guardrail/verdict-cache, https://docs.rs/crate/assay-core/2.10.0/source/src/judge/mod.rs | High |
| Verify the quote mechanically: normalised exact substring of the source. Failed match gives "unknown" or regrade, never "pass" | Judges can invent plausible evidence; I found no tool that documents this check, so it is my inference | https://platform.claude.com/docs/en/build-with-claude/citations (pointer validity only) | Medium |
| Report the score as items met by tier, plus "all required items met" as a separate gate. Do not let weighted items offset a failed must-have | Averages hide tail failures | https://hamel.dev/blog/posts/evals-faq/index.html, https://tianpan.co/blog/2026-06-03-the-eval-rubric-that-weighted-tone-next-to-correctness-and-quietly-selected-against-being-right | Medium |
| Show "unknown" separately, not as a fail and not in the score denominator silently | Keeps the score honest | Design inference | Medium |
| Grade each criterion in its own call, with only the needed section where possible | Prompt length and complexity hurt judges | https://arxiv.org/html/2406.12624, https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents | Medium |
| Ask for the quote and reason before the verdict, then store both | Anthropic and Husain pattern | https://platform.claude.com/docs/en/test-and-evaluate/develop-tests, https://hamel.dev/blog/posts/llm-judge/ | Medium |

### Add

| Addition | Reason | Source | Confidence |
|---|---|---|---|
| A golden set per document type: human pass/fail labels with short critiques; dev and test split; report TPR and TNR per criterion | Percent agreement can hide a useless judge | https://hamel.dev/blog/posts/llm-judge/ | High |
| Size target: start near 30 labelled examples, aim for 100 per failure mode, and treat fewer than 60 as wide confidence intervals | Husain's numbers; his own rules of thumb, not a statistical standard | https://hamel.dev/blog/posts/llm-judge/ | Low to medium (a document library may not have this many) |
| Use Krippendorff's alpha or kappa for run-to-run and human agreement | Accuracy overstated agreement (0.827 vs alpha 0.478) | https://arxiv.org/html/2510.27106 | High |
| Run twice or three times for borderline or low-confidence criteria and take the majority; flag disagreement as "unknown" | Same-prompt repeats disagree; voting improved accuracy a little | https://arxiv.org/html/2510.27106 | Medium |
| Regrade policy: when the judge model, prompt or rubric changes, rerun the golden set first. Only regrade documents if agreement holds. Keep old verdicts labelled with their judge | Version shift changes scores | https://tianpan.co/blog/2026-04-23-llm-judge-drift-evaluator-upgrade-phantom-regression, https://arxiv.org/pdf/2611.20608 | Medium |
| Optional second grader from a different family on high-stakes or flaky criteria | PoLL; self-preference | https://arxiv.org/abs/2404.18796 | Medium |
| A human override record: who, when, which criterion, reason. Feed overrides into the golden set | LangSmith does the few-shot feedback part; I found no tool with an appeal record | https://docs.langchain.com/langsmith/create-few-shot-evaluators | Medium for feedback; low for the appeal design (my inference) |
| Treat the document's own claims ("this meets X") as untrusted; ask the grader to judge the content, not the assertion | Framing bias exists; no direct study | https://www.cs.unh.edu/~dietz/papers/farzi2026sycophancy.pdf (snippet only) | Low |
| Read a sample of verdicts every release | Anthropic: you will not know graders work unless you read them | https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents | High |
| Keep the LLM noise budget low: report only criteria that fail with a quote, and cap the number of fixes per run | Code-review bots lose users through noise | https://arxiv.org/html/2508.18771v1 | Medium |

---

## 4. Where the evidence is thin

- **No controlled study of "must quote" for judging documents.** Support is Anthropic guidance and the intuition that quotes make errors visible.
- **No study of quote verification** by substring match for judge outputs.
- **Binary versus Likert for document criteria.** Strong practitioner opinion and one vendor test with charts only. Academic tests are mostly on summaries and chat answers.
- **Long documents.** Only a 2026 benchmark paper (snippet only). Nothing on cross-section or cross-document consistency judged by an LLM.
- **Reasoning before verdict.** Mixed. No controlled order test (reason-then-label vs label-then-reason) found.
- **Author-framing anchoring.** Only a loosely related narrator-framing paper.
- **Appeal and waiver processes.** No published tool design found.
- **Sample sizes.** Husain's 100-200 labels per failure mode is a practice rule. Whether it fits a small document library is unknown.
- **Search snippets I did not open.** Several 2026 arXiv items (2604.23178, 2604.23478, 2604.01375, 2606.01629, 2606.07130, 2604.17114, 2608.21298, 2611.20608, 2611.36969), the ACL 2026 CoT papers, and the Springer requirements paper were seen only in search results. Treat their claims as unverified until opened.
- **Not covered:** Braintrust docs (my search returned only LangSmith material), OpenAI Evals graders in depth (platform being retired), TruLens current API, DeepEval current API (it changed across versions), promptfoo's llm-rubric default threshold (not found), and VectorLint's repository (URL not confirmed).
- **Blog sources** (tianpan.co) are practitioner opinion, not peer-reviewed.
- **Search tool caution.** The tool summarised pages. Figures above come from those summaries or from fetched pages; the MT-Bench, Rating Roulette, Husain and Yan figures come from pages I fetched. Re-check a number against the primary paper before quoting it in a decision document.

---

## 5. Source list

Papers
1. Zheng et al., Judging LLM-as-a-Judge with MT-Bench and Chatbot Arena: https://arxiv.org/html/2306.05685v4
2. Liu et al., G-Eval: https://arxiv.org/abs/2303.16634
3. Kim et al., Prometheus: https://arxiv.org/abs/2310.08491 ; repo https://github.com/kaistAI/Prometheus
4. Wang et al., Large Language Models are not Fair Evaluators: https://arxiv.org/pdf/2305.17926v1.pdf (snippet)
5. Wataoka et al., Self-Preference Bias in LLM-as-a-Judge: https://arxiv.org/html/2410.21819v1
6. Thakur et al., Judging the Judges: https://arxiv.org/html/2406.12624
7. Verga et al., Replacing Judges with Juries (PoLL): https://arxiv.org/abs/2404.18796
8. Chan et al., ChatEval: https://arxiv.org/abs/2308.07201
9. Rating Roulette, self-inconsistency in LLM judges: https://arxiv.org/html/2510.27106
10. TICKing All the Boxes: https://arxiv.org/abs/2410.03608
11. CheckEval: https://arxiv.org/abs/2403.18771
12. Liang et al., LLM feedback on research papers: https://arxiv.org/abs/2310.01783
13. The AI Scientist: https://arxiv.org/pdf/2408.06292 ; ReviewerToo https://arxiv.org/pdf/2510.08867v1 ; independent evaluation https://arxiv.org/pdf/2502.14297
14. Kim and Jo, GPT-4 for automated essay scoring: https://arxiv.org/html/2407.05733v1 (snippet)
15. Lubos et al., LLMs for requirements quality assurance: https://arxiv.org/abs/2408.10886
16. Survey on LLM-as-a-Judge: https://arxiv.org/html/2411.15594v6 (snippet)
17. Justice or Prejudice? (CALM): https://arxiv.org/pdf/2410.02736 (snippet)
18. Code review in practice: https://arxiv.org/html/2412.18531v2 ; GitHub Actions review study https://arxiv.org/html/2508.18771v1 ; WirelessCar-style field study https://arxiv.org/html/2505.16339v1
19. Long-form judge benchmark: https://arxiv.org/html/2606.01629v1 (snippet)
20. Judge version drift in peer review: https://arxiv.org/pdf/2611.20608 (snippet)

Practitioner writing and docs
21. Husain, creating an LLM judge: https://hamel.dev/blog/posts/llm-judge/
22. Husain, evals FAQ: https://hamel.dev/blog/posts/evals-faq/index.html
23. Yan, evaluating LLM-evaluators: https://eugeneyan.com/writing/llm-evaluators/ ; product evals https://eugeneyan.com/writing/product-evals/
24. Arize, binary vs score evals: https://arize.com/blog/testing-binary-vs-score-llm-evals-on-the-latest-models/
25. Anthropic, define success criteria and build evaluations: https://platform.claude.com/docs/en/test-and-evaluate/develop-tests
26. Anthropic, demystifying evals for AI agents: https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents
27. Anthropic, long-context prompting tips: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/long-context-tips ; research note https://www.anthropic.com/research/prompting-long-context
28. Anthropic, Citations: https://platform.claude.com/docs/en/build-with-claude/citations
29. OpenAI, evaluation best practices: https://developers.openai.com/api/docs/guides/evaluation-best-practices
30. DeepEval DAG: https://www.deepeval.com/docs/metrics-dag
31. Ragas AspectCritic: https://docs.ragas.io/en/stable/concepts/metrics/available_metrics/aspect_critic/
32. promptfoo model-graded: https://www.promptfoo.dev/docs/configuration/expected-outputs/model-graded ; reference https://www.promptfoo.dev/docs/configuration/reference
33. Inspect AI multiple scorers: https://inspect.aisi.org.uk/multiple-scorers.html
34. LangSmith few-shot evaluators: https://docs.langchain.com/langsmith/create-few-shot-evaluators
35. TruLens stock feedback functions: https://trulens.org/trulens/evaluation/feedback_implementations/stock
36. Thoughtworks Radar on Vale: https://www.thoughtworks.com/radar/tools/vale ; Grafana prose linting https://grafana.com/docs/writers-toolkit/review/lint-prose.md
37. VectorLint (package listing and Action guide): https://www.pkgstats.com/pkg:vectorlint , https://dev.to/ayomideonibokun/automate-content-quality-with-vectorlint-github-action-5d4g
38. Judge cache designs: https://docs.rs/crate/assay-core/2.10.0/source/src/judge/mod.rs , https://cisco-ai-defense.github.io/docs/defenseclaw/guardrail/verdict-cache
39. Microsoft, making evaluations cost-efficient: https://techcommunity.microsoft.com/blog/azure-ai-foundry-blog/making-evaluations-cost-efficient/4561786
40. Blogs (opinion): https://tianpan.co/blog/2026-04-23-llm-judge-drift-evaluator-upgrade-phantom-regression , https://tianpan.co/blog/2026-06-03-the-eval-rubric-that-weighted-tone-next-to-correctness-and-quietly-selected-against-being-right
