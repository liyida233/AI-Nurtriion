# FYP implementation and acceptance

Use this checklist with the original FYP1 proposal, the revised proposal, and
the FYP2 assessment forms. The prototype uses synthetic data for repeatable
verification. Record actual participants and outcomes separately after UAT.

| Proposal area | Implemented evidence | Acceptance check |
| --- | --- | --- |
| Workout tracking | Date-scoped history, multiple exercises, volume and frequency, progressive-load and muscle-group indicators | Save a session with 3 sets of 10 reps at 40 kg. Verify an increase of 1,200 kg for the same range. |
| Nutrition tracking | Daily journal, macros, user-owned meal templates and logging coverage | Save two journal entries as a template, log them again, and verify the new totals. |
| Energy and body progress | Profile-based TDEE, separate MET-based workout estimate, daily chart, seven-day moving average, rule-based outlook and abrupt-entry flag | Check a supported category and profile. Remove a day of meal logs and verify that calorie balance becomes unavailable. |
| Goal management | Milestones, feasibility checks, overdue guidance and real-log comparisons | Set a weekly target of three sessions and record one. Verify one of three across the dashboard, recommendation context and report. |
| Recommendations | Rule-based demo mode, optional external model, structured context, safety checks, feedback | Verify that a suitability choice changes the next response. Compare the configured provider with rule-based output using synthetic data. |
| Reporting | Manual or scheduled reports, PDF and HTML, optional external-model commentary on manual reports | Compare report and dashboard totals for the same period. Confirm that an unavailable provider leaves the calculated report available. |

The [2024 Adult Compendium](https://pacompendium.com/adult-compendium/)
supplies representative MET values. These category estimates use profile weight
and recorded duration. The TDEE calculation stays separate. The weight outlook
is a heuristic and requires recent data, meal coverage and agreement between
the observed trend and estimated balance. It has no predictive validity study.

## Live model evaluation

Configure the backend with an OpenAI-compatible provider as described in the
repository README. Use synthetic records only. Exercise workout planning, meal
suggestions, weekly feedback and manual report commentary. Include a sparse-log
case and a case with a logged suitability preference. For each run record the
model, timestamp, response time, whether the result uses supplied evidence, any
unsupported claims, and whether the output is actionable. The automated
provider tests use a local HTTP fixture and do not measure live output quality.

## User acceptance and collaboration

Ask a participant to use a synthetic account and complete the table's workout,
nutrition, goal and report tasks. Let them attempt the task before offering
help. Record completion, observable errors, time, and one specific improvement.
Ask the collaborator to review the findings and record any agreed change.

| Date | Participant role | Task | Expected result | Observed result | Feedback or follow-up |
| --- | --- | --- | --- | --- | --- |
| Pending | Pending | Workout, template, goal and report workflow | Complete the task and explain the displayed result | Pending | Pending |

Before submission, attach the completed acceptance records and update the viva
and report to reflect the observed results. Confirm course code, student
details, supervisor name and submission date against the faculty template.
