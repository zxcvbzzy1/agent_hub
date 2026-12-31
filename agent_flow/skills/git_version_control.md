---
name: 用 git 管理代码版本
description: 写代码时用 git 建仓库、提交、查看改动和历史、退回到以前的版本
tags: git, 版本, 版本管理, 提交, commit, 仓库, diff, 历史, 回退, 撤销, 分支, 代码, 编程
---

写代码和修改代码时，用 bash 工具执行 git 命令管理版本。

先判断目录属于谁：
- 工作目录的名称是 32 位编号：由系统新建，可以自己建仓库和提交到本地。
- 其它目录：是用户自己的项目，用户要求时才能提交、切换分支或新建仓库。

在系统新建的目录里：
1. 开始前执行 `git status`。提示不是仓库时执行 `git init`，已有文件先提交一次，作为可以退回的起点。
2. 写入 `.gitignore`，排除 `.agent_inputs/`、依赖目录、构建结果、日志和 `.env`。
3. 每完成一部分并验证后，用 `git add <文件>` 只暂存自己修改的文件，再用 `git commit -m "说明"` 提交。其他智能体可能同时在这个目录里工作，不要用 `git add -A`。
4. 提示缺少提交人时，只对这次提交指定：`git -c user.name=AgentHub -c user.email=agent@localhost commit -m "说明"`，不要修改全局设置。
5. 提示 `index.lock` 已存在时，说明另一个 git 命令正在执行，稍等再试，不要删除它。

查看和退回：
- 查看改动用 `git diff`，查看历史用 `git log --oneline -20`，查看旧内容用 `git show <提交>:<文件>`。
- 退回已经提交的改动用 `git revert --no-edit <提交>`，会保留历史。
- 只退回一个文件时，先确认它没有未提交的改动，再执行 `git restore --source=<提交> <文件>`，然后提交。

用户要求时才能执行：
- `git push`，以及添加或修改远端地址。
- `git reset --hard`、`git clean -f`、`git restore` 或 `git checkout` 覆盖没有提交的改动、`git branch -D`、`git stash drop`。
- 改写已有的提交，例如 `git commit --amend`、`git rebase`。

用户要看修改并逐个确认时，用 `diff_editor` 的 `propose_edit`，不要直接写入。
