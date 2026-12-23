<?xml version="1.0" encoding="UTF-8"?>
<!-- Runs the official FeRD Schematron for profile EN16931 unchanged and only reports locations
     with prefixes (/rsm:CrossIndustryInvoice/...) instead of *:name[namespace-uri()=...]. -->
<xsl:stylesheet xmlns:xsl="http://www.w3.org/1999/XSL/Transform" version="1.0">
  <xsl:import href="../ferd/Schema/3_Factur-X_1.09.2_EN16931/_XSLT_EN16931/FACTUR-X_EN16931.xslt"/>
  <xsl:template match="*" mode="schematron-select-full-path">
    <xsl:apply-templates mode="schematron-get-full-path-3" select="."/>
  </xsl:template>
</xsl:stylesheet>
