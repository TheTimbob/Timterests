# Architecture

Each hosting architecture is a numbered version. The highest number is the target, or current once it ships.

| Version | Hosting                  | Diagram       |
| ------- | ------------------------ | ------------- |
| v1      | Lightsail container      | ![v1](v1.png) |
| v2      | Lambda behind CloudFront | ![v2](v2.png) |

The diagrams are code, built with [diagrams](https://diagrams.mingrammer.com/). To add a version, copy the latest `vN.py` to `vN+1.py`, set its title and `filename` to match, and add a row above. Then regenerate everything:

```bash
make diagrams
```

Needs [Graphviz](https://graphviz.org/) (`brew install graphviz`) and [uv](https://docs.astral.sh/uv/).
