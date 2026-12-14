const LABELS = {
  rejected: {
    name: "rejected",
    color: "b60205",
    description: "CI failed. Removed automatically once every check passes.",
  },
  architecture: {
    name: "architecture violation",
    color: "b60205",
    description:
      "The frontend or backend architecture check failed. See the bot comments for where.",
  },
  review: {
    name: "ready for review",
    color: "0075ca",
    description: "CI passed. Waiting for review of this commit.",
  },
  revision: {
    name: "revision requested",
    color: "fbca04",
    description: "A reviewer requested changes. Waiting for a clean revision.",
  },
  conflict: {
    name: "merge conflict",
    color: "b60205",
    description: "Conflicts with the pull request's base branch",
  },
  stale: {
    name: "stale",
    color: "ededed",
    description: "Pull request open for more than 21 days",
  },
  ready: {
    name: "ready to merge",
    color: "0e8a16",
    description: "CI passed and the current commit is approved and mergeable.",
  },
};

/**
 * Adds the labels that apply and removes the ones that no longer do. A label
 * whose wanted value is undefined is left as it is.
 */
async function syncLabels(github, core, repo, pr, wanted) {
  const issue = { ...repo, issue_number: pr.number };
  const labels = new Set(pr.labels.map((label) => label.name.toLowerCase()));
  // Remove obsolete states first. Never replace labels managed by people or other jobs.
  for (const [key, { name }] of Object.entries(LABELS)) {
    if (wanted[key] !== false || !labels.has(name)) continue;
    try {
      await github.rest.issues.removeLabel({ ...issue, name });
      core.info(`Removed "${name}" from #${pr.number}`);
    } catch (error) {
      if (error.status !== 404) throw error;
    }
  }
  for (const [key, label] of Object.entries(LABELS)) {
    if (wanted[key] !== true || labels.has(label.name)) continue;
    await ensureLabel(github, repo.owner, repo.repo, label);
    await github.rest.issues.addLabels({ ...issue, labels: [label.name] });
    core.info(`Labeled #${pr.number} "${label.name}"`);
  }
}

/** Creates the label with its color and description the first time. */
async function ensureLabel(github, owner, repo, label) {
  try {
    await github.rest.issues.getLabel({ owner, repo, name: label.name });
  } catch (error) {
    if (error.status !== 404) throw error;
    try {
      await github.rest.issues.createLabel({ owner, repo, ...label });
    } catch (createError) {
      // Another run created it first.
      if (createError.status !== 422) throw createError;
    }
  }
}

const clear = { review: false, revision: false, ready: false };
const isStale = (pr) =>
  pr.labels.some((label) => label.name.toLowerCase() === "stale");

async function getReviews(github, repo, pr) {
  // GitHub selects each writer's latest decision, ignoring comments and dismissals.
  const reviews = [];
  let after = null;
  let pull;
  do {
    const { repository } = await github.graphql(
      `
      query($owner: String!, $repo: String!, $number: Int!, $after: String) {
        repository(owner: $owner, name: $repo) {
          pullRequest(number: $number) {
            headRefOid
            reviewDecision
            latestOpinionatedReviews(first: 100, after: $after, writersOnly: true) {
              nodes { state author { __typename login } commit { oid } }
              pageInfo { hasNextPage endCursor }
            }
          }
        }
      }`,
      { ...repo, number: pr.number, after },
    );
    pull = repository.pullRequest;
    if (pull.headRefOid !== pr.head.sha) return null;
    const { nodes, pageInfo } = pull.latestOpinionatedReviews;
    reviews.push(
      ...nodes.filter(
        (review) =>
          review.author?.__typename === "User" &&
          review.author.login !== pr.user.login,
      ),
    );
    after = pageInfo.hasNextPage ? pageInfo.endCursor : null;
  } while (after);
  return { reviews, decision: pull.reviewDecision };
}

// Review events and the QA sweep must verify the latest CI run for this exact
// head. Fork runs may have an empty pull_requests array.
async function ciPassed(github, repo, pr) {
  if (
    pr.labels.some((label) =>
      ["rejected", "architecture violation"].includes(label.name.toLowerCase()),
    )
  )
    return false;
  const { data } = await github.rest.actions.listWorkflowRuns({
    ...repo,
    workflow_id: "ci.yml",
    event: "pull_request",
    head_sha: pr.head.sha,
    per_page: 100,
  });
  const run = data.workflow_runs.find(
    (run) =>
      run.head_repository?.id === pr.head.repo?.id &&
      run.head_branch === pr.head.ref &&
      (!run.pull_requests?.length ||
        run.pull_requests.some((item) => item.number === pr.number)),
  );
  return run?.conclusion === "success";
}

async function readiness(github, repo, pr, { reviews, decision }, passed) {
  const current = reviews.filter(
    (review) => review.commit?.oid === pr.head.sha,
  );
  const changes = (review) => review.state === "CHANGES_REQUESTED";
  if (current.some(changes)) return { ...clear, revision: true };
  passed ??= await ciPassed(github, repo, pr);
  if (!passed && reviews.some(changes)) {
    return { ...clear, revision: true };
  }
  if (!passed || pr.draft || pr.mergeable === false) return clear;
  // A fresh revision can re-enter review, but cannot override a pending
  // request from another reviewer or a stricter branch protection rule.
  const approved =
    current.some((review) => review.state === "APPROVED") &&
    !reviews.some(changes) &&
    (decision === "APPROVED" || decision === null);
  return {
    ...clear,
    review: !approved,
    ready: approved && pr.mergeable === true,
  };
}

async function refreshReadiness({
  github,
  core,
  context,
  number,
  headSha,
  passed,
  pr,
}) {
  const repo = context.repo;
  if (!pr) {
    // A review can arrive while GitHub is still calculating mergeability.
    for (const delay of [0, 2000, 5000]) {
      if (delay) await new Promise((resolve) => setTimeout(resolve, delay));
      ({ data: pr } = await github.rest.pulls.get({
        ...repo,
        pull_number: number,
      }));
      if (pr.mergeable != null || isStale(pr) || pr.state !== "open") break;
    }
  }
  if (pr.state !== "open" || (headSha && pr.head.sha !== headSha)) return;
  if (isStale(pr)) return syncLabels(github, core, repo, pr, clear);

  const conflict = pr.mergeable == null ? undefined : !pr.mergeable;
  let wanted;
  try {
    const opinions = await getReviews(github, repo, pr);
    if (!opinions) return;
    wanted = await readiness(github, repo, pr, opinions, passed);
  } catch (error) {
    // A review API failure must not leave a misleading merge label or
    // prevent the QA scan from reporting a known conflict.
    await syncLabels(github, core, repo, pr, { ready: false, conflict });
    throw error;
  }
  await syncLabels(github, core, repo, pr, { ...wanted, conflict });
}

module.exports = { refreshReadiness, syncLabels, isStale, clear };
