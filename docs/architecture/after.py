"""Target hosting: Lambda behind CloudFront."""

from diagrams import Cluster, Diagram, Edge
from diagrams.aws.compute import ECR, Lambda
from diagrams.aws.cost import Budgets
from diagrams.aws.management import SystemsManagerParameterStore
from diagrams.aws.network import CloudFront, Route53
from diagrams.aws.security import CertificateManager, Cognito, WAF
from diagrams.aws.security import IdentityAndAccessManagementIamRole as IAMRole
from diagrams.aws.storage import S3
from diagrams.onprem.ci import GithubActions
from diagrams.onprem.client import Users

graph_attr = {"splines": "spline", "nodesep": "1.0", "ranksep": "1.5", "pad": "0.5"}

with Diagram("After: Lambda behind CloudFront", filename="after", show=False, direction="LR", graph_attr=graph_attr):
    users = Users("Visitors")
    dns = Route53("Route53\ntimterests.com")
    ci = GithubActions("GitHub Actions")

    with Cluster("us-east-1 (edge)"):
        cert = CertificateManager("ACM cert\napex + www")
        waf = WAF("WAF rate rule")
        cdn = CloudFront("CloudFront\nwww redirect")

    with Cluster("us-east-2"):
        deploy_role = IAMRole("OIDC deploy role")
        registry = ECR("ECR image")
        app = Lambda("Lambda function URL\nWeb Adapter, arm64")
        params = SystemsManagerParameterStore("SSM secrets")
        bucket = S3("S3 content bucket")
        pool = Cognito("Cognito user pool\nGoogle federation")

    budget = Budgets("Budget alert\n(account-wide)")

    users >> dns >> Edge(headport="w") >> cdn
    ci >> Edge(style="invis") >> budget
    cdn - Edge(style="dashed") - cert
    cdn - Edge(style="dashed") - waf
    cdn >> Edge(label="/assets/*, default\n+ origin secret") >> app
    cdn >> Edge(label="/storage/* via OAC\nimages/ only", headport="e") >> bucket
    app >> Edge(label="exec role:\nread/write in memory") >> bucket
    app >> Edge(label="secrets at startup") >> params
    app >> Edge(label="sign-in") >> pool
    ci >> Edge(label="OIDC") >> deploy_role >> Edge(label="push") >> registry >> Edge(label="update") >> app
