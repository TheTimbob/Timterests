"""Current hosting: a Lightsail container service."""

from diagrams import Cluster, Diagram, Edge
from diagrams.aws.compute import Lightsail
from diagrams.aws.network import Route53
from diagrams.aws.security import Cognito
from diagrams.aws.security import IdentityAndAccessManagementIamLongTermSecurityCredential as StaticKeys
from diagrams.aws.storage import S3
from diagrams.onprem.ci import GithubActions
from diagrams.onprem.client import Users

graph_attr = {"splines": "spline", "nodesep": "1.0", "ranksep": "1.5", "pad": "0.5"}

with Diagram("Before: Lightsail", filename="before", show=False, direction="LR", graph_attr=graph_attr):
    users = Users("Visitors")
    dns = Route53("Route53\ntimterests.com")
    ci = GithubActions("GitHub Actions")
    keys = StaticKeys("Static IAM keys")

    with Cluster("us-east-2"):
        app = Lightsail("Container service\nnano, Lightsail cert\napex + www")
        bucket = S3("S3 content bucket")
        pool = Cognito("Cognito user pool\nGoogle federation")

    users >> dns >> app
    app >> Edge(label="download to\nlocal cache") >> bucket
    app >> Edge(label="sign-in") >> pool
    keys >> Edge(style="dashed", label="deploy") >> ci >> Edge(label="push image") >> app
    keys >> Edge(style="dashed", label="runtime env") >> app
